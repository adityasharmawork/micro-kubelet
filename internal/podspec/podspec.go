package podspec

import (
	"encoding/json"
	"fmt"
	"os"
)

// ImagePullPolicy determines when to pull a container image.
type ImagePullPolicy string

const (
	ImagePullAlways       ImagePullPolicy = "Always"
	ImagePullIfNotPresent ImagePullPolicy = "IfNotPresent"
	ImagePullNever        ImagePullPolicy = "Never"
)

// RestartPolicy determines when to restart a container.
type RestartPolicy string

const (
	RestartAlways    RestartPolicy = "Always"
	RestartOnFailure RestartPolicy = "OnFailure"
	RestartNever     RestartPolicy = "Never"
)

// PodSpec represents a single desired pod, analogous to v1.Pod in Kubernetes.
type PodSpec struct {
	Name            string            `json:"name"`
	Image           string            `json:"image"`
	Command         []string          `json:"command,omitempty"`
	Env             map[string]string `json:"env,omitempty"`
	ImagePullPolicy ImagePullPolicy   `json:"imagePullPolicy,omitempty"`
	RestartPolicy   RestartPolicy     `json:"restartPolicy,omitempty"`
}

// DesiredState represents the full desired state file, analogous to
// what the API server holds for a single node's assigned pods.
type DesiredState struct {
	Pods []PodSpec `json:"pods"`
}

// LoadDesiredState reads and parses desired_state.json from the given path.
func LoadDesiredState(path string) (*DesiredState, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open state file: %w", err)
	}
	defer f.Close()

	var ds DesiredState
	if err := json.NewDecoder(f).Decode(&ds); err != nil {
		return nil, fmt.Errorf("decode state file: %w", err)
	}

	ds.applyDefaults()

	if err := ds.Validate(); err != nil {
		return nil, fmt.Errorf("validate state: %w", err)
	}

	return &ds, nil
}

// applyDefaults sets default values for fields that were not specified.
func (ds *DesiredState) applyDefaults() {
	for i := range ds.Pods {
		if ds.Pods[i].ImagePullPolicy == "" {
			ds.Pods[i].ImagePullPolicy = ImagePullIfNotPresent
		}
		if ds.Pods[i].RestartPolicy == "" {
			ds.Pods[i].RestartPolicy = RestartAlways
		}
	}
}

// Validate checks the desired state for errors.
func (ds *DesiredState) Validate() error {
	seen := make(map[string]bool)
	for _, pod := range ds.Pods {
		if pod.Name == "" {
			return fmt.Errorf("pod name cannot be empty")
		}
		if pod.Image == "" {
			return fmt.Errorf("pod %q: image cannot be empty", pod.Name)
		}
		if seen[pod.Name] {
			return fmt.Errorf("duplicate pod name: %q", pod.Name)
		}
		seen[pod.Name] = true

		switch pod.ImagePullPolicy {
		case ImagePullAlways, ImagePullIfNotPresent, ImagePullNever:
		default:
			return fmt.Errorf("pod %q: invalid imagePullPolicy: %q", pod.Name, pod.ImagePullPolicy)
		}

		switch pod.RestartPolicy {
		case RestartAlways, RestartOnFailure, RestartNever:
		default:
			return fmt.Errorf("pod %q: invalid restartPolicy: %q", pod.Name, pod.RestartPolicy)
		}
	}
	return nil
}
