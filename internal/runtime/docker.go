package runtime

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/adityasharmawork/micro-kubelet/internal/podspec"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
)

const (
	// LabelManagedBy identifies containers managed by micro-kubelet.
	LabelManagedBy = "managed-by"
	// LabelPodName stores the pod name on the container.
	LabelPodName = "micro-kubelet/pod-name"
	// LabelManager is the value for the managed-by label.
	LabelManager = "micro-kubelet"
	// ContainerPrefix is prepended to pod names for container naming.
	ContainerPrefix = "microkubelet-"
	// StopTimeoutSeconds is the grace period before force-killing a container.
	StopTimeoutSeconds = 10
)

// DockerRuntime implements ContainerRuntime using the Docker Engine API.
type DockerRuntime struct {
	client *client.Client
	logger *slog.Logger
}

// NewDockerRuntime creates a new Docker runtime client.
func NewDockerRuntime(logger *slog.Logger) (*DockerRuntime, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}
	return &DockerRuntime{client: cli, logger: logger}, nil
}

// Ping checks if the Docker daemon is reachable.
func (d *DockerRuntime) Ping(ctx context.Context) error {
	_, err := d.client.Ping(ctx)
	if err != nil {
		return fmt.Errorf("docker ping: %w", err)
	}
	return nil
}

// ListManagedContainers returns all containers with the micro-kubelet label.
// Includes all states (running, exited, created) so the reconciler can make decisions.
func (d *DockerRuntime) ListManagedContainers(ctx context.Context) ([]ManagedContainer, error) {
	f := filters.NewArgs(
		filters.Arg("label", LabelManagedBy+"="+LabelManager),
	)

	containers, err := d.client.ContainerList(ctx, container.ListOptions{
		All:     true, // include stopped containers
		Filters: f,
	})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}

	managed := make([]ManagedContainer, 0, len(containers))
	for _, c := range containers {
		mc := ManagedContainer{
			ID:      c.ID,
			PodName: c.Labels[LabelPodName],
			Image:   c.Image,
			State:   c.State,
		}

		// Inspect to get exit code and start time for exited containers.
		info, err := d.client.ContainerInspect(ctx, c.ID)
		if err == nil && info.State != nil {
			mc.ExitCode = info.State.ExitCode
			if t, err := time.Parse(time.RFC3339Nano, info.State.StartedAt); err == nil {
				mc.StartedAt = t
			}
		}

		managed = append(managed, mc)
	}

	return managed, nil
}

// PullImage pulls a container image based on the pull policy.
func (d *DockerRuntime) PullImage(ctx context.Context, imageName string, policy podspec.ImagePullPolicy) error {
	switch policy {
	case podspec.ImagePullNever:
		return nil

	case podspec.ImagePullIfNotPresent:
		// Check if image already exists locally.
		imgs, err := d.client.ImageList(ctx, image.ListOptions{
			Filters: filters.NewArgs(filters.Arg("reference", imageName)),
		})
		if err != nil {
			return fmt.Errorf("list images: %w", err)
		}
		if len(imgs) > 0 {
			d.logger.Info("image already present, skipping pull", "image", imageName)
			return nil
		}
	}

	// ImagePullAlways or image not present locally.
	d.logger.Info("pulling image", "image", imageName)
	reader, err := d.client.ImagePull(ctx, imageName, image.PullOptions{})
	if err != nil {
		return fmt.Errorf("pull image %s: %w", imageName, err)
	}
	defer reader.Close()
	// Drain the reader to complete the pull.
	if _, err := io.Copy(io.Discard, reader); err != nil {
		return fmt.Errorf("reading pull response for %s: %w", imageName, err)
	}

	d.logger.Info("image pulled successfully", "image", imageName)
	return nil
}

// CreateAndStartContainer creates and starts a container for the given pod spec.
// Returns the container ID.
func (d *DockerRuntime) CreateAndStartContainer(ctx context.Context, spec podspec.PodSpec) (string, error) {
	// Pull image first.
	if err := d.PullImage(ctx, spec.Image, spec.ImagePullPolicy); err != nil {
		return "", err
	}

	// Build environment variables slice.
	var env []string
	for k, v := range spec.Env {
		env = append(env, k+"="+v)
	}

	// Container config.
	cfg := &container.Config{
		Image: spec.Image,
		Labels: map[string]string{
			LabelManagedBy: LabelManager,
			LabelPodName:   spec.Name,
		},
		Env: env,
	}
	if len(spec.Command) > 0 {
		cfg.Cmd = spec.Command
	}

	containerName := ContainerPrefix + spec.Name

	// Remove any existing container with the same name (could be leftover from a crash).
	d.removeIfExists(ctx, containerName)

	resp, err := d.client.ContainerCreate(ctx, cfg, nil, nil, nil, containerName)
	if err != nil {
		return "", fmt.Errorf("create container %s: %w", spec.Name, err)
	}

	if err := d.client.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		// Clean up the created-but-not-started container.
		_ = d.client.ContainerRemove(ctx, resp.ID, container.RemoveOptions{Force: true})
		return "", fmt.Errorf("start container %s: %w", spec.Name, err)
	}

	d.logger.Info("container started", "pod", spec.Name, "id", shortID(resp.ID))
	return resp.ID, nil
}

// StopAndRemoveContainer gracefully stops (with timeout) then removes a container.
func (d *DockerRuntime) StopAndRemoveContainer(ctx context.Context, containerID string) error {
	// Verify this container is managed by micro-kubelet before removing.
	info, err := d.client.ContainerInspect(ctx, containerID)
	if err == nil && info.Config != nil {
		if info.Config.Labels[LabelManagedBy] != LabelManager {
			return fmt.Errorf("container %s is not managed by micro-kubelet, refusing to remove", shortID(containerID))
		}
	}

	timeout := StopTimeoutSeconds
	stopOpts := container.StopOptions{Timeout: &timeout}

	if err := d.client.ContainerStop(ctx, containerID, stopOpts); err != nil {
		// If the container is already stopped, that's fine — just log and continue to remove.
		d.logger.Debug("container stop returned error (may already be stopped)",
			"id", shortID(containerID), "error", err)
	}

	if err := d.client.ContainerRemove(ctx, containerID, container.RemoveOptions{}); err != nil {
		return fmt.Errorf("remove container %s: %w", shortID(containerID), err)
	}

	d.logger.Info("container stopped and removed", "id", shortID(containerID))
	return nil
}

// removeIfExists removes a managed container by name if it exists. Used for cleanup
// before creating a new container with the same name.
func (d *DockerRuntime) removeIfExists(ctx context.Context, name string) {
	c, err := d.client.ContainerInspect(ctx, name)
	if err != nil {
		return // container doesn't exist, nothing to do
	}

	// Only remove if it's managed by micro-kubelet.
	if c.Config == nil || c.Config.Labels[LabelManagedBy] != LabelManager {
		d.logger.Warn("container with matching name exists but is not managed by micro-kubelet, skipping",
			"name", name)
		return
	}

	timeout := StopTimeoutSeconds
	if err := d.client.ContainerStop(ctx, c.ID, container.StopOptions{Timeout: &timeout}); err != nil {
		d.logger.Debug("failed to stop existing container during cleanup", "name", name, "error", err)
	}
	if err := d.client.ContainerRemove(ctx, c.ID, container.RemoveOptions{Force: true}); err != nil {
		d.logger.Debug("failed to remove existing container during cleanup", "name", name, "error", err)
	}
}

// shortID returns the first 12 characters of a container ID, or the full ID if shorter.
func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
