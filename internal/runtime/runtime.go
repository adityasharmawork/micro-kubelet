package runtime

import (
	"context"
	"time"

	"github.com/adityasharmawork/micro-kubelet/internal/podspec"
)

// ContainerRuntime abstracts the container runtime, inspired by Kubernetes CRI.
// This allows swapping Docker for another runtime or a mock in tests.
type ContainerRuntime interface {
	// Ping checks if the container runtime is reachable.
	Ping(ctx context.Context) error

	// ListManagedContainers returns all containers managed by micro-kubelet.
	ListManagedContainers(ctx context.Context) ([]ManagedContainer, error)

	// CreateAndStartContainer pulls the image (if needed) and starts a container.
	// Returns the container ID.
	CreateAndStartContainer(ctx context.Context, spec podspec.PodSpec) (string, error)

	// StopAndRemoveContainer gracefully stops then removes a container.
	StopAndRemoveContainer(ctx context.Context, containerID string) error

	// PullImage pulls a container image based on the pull policy.
	PullImage(ctx context.Context, image string, policy podspec.ImagePullPolicy) error
}

// ManagedContainer represents a container that micro-kubelet is managing.
type ManagedContainer struct {
	ID        string
	PodName   string
	Image     string
	State     string // "running", "exited", "created", "removing"
	ExitCode  int
	StartedAt time.Time
}
