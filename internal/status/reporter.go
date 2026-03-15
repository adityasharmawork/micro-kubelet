package status

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"time"
)

// NodeStatus represents what micro-kubelet reports about its state,
// analogous to kubelet reporting node/pod status back to the API server.
type NodeStatus struct {
	LastSync    time.Time   `json:"lastSync"`
	Healthy     bool        `json:"healthy"`
	PodStatuses []PodStatus `json:"podStatuses"`
	Error       string      `json:"error,omitempty"`
}

// PodStatus represents the observed state of a single pod.
type PodStatus struct {
	Name        string `json:"name"`
	Phase       string `json:"phase"` // Running, Succeeded, Failed, Pending, Unknown
	ContainerID string `json:"containerID,omitempty"`
	Image       string `json:"image"`
	Ready       bool   `json:"ready"`
}

// Reporter writes the current observed state to a status file.
type Reporter struct {
	outputPath string
	logger     *slog.Logger
}

// NewReporter creates a new status reporter.
func NewReporter(outputPath string, logger *slog.Logger) *Reporter {
	return &Reporter{outputPath: outputPath, logger: logger}
}

// Report writes the current status to the output file.
func (r *Reporter) Report(status NodeStatus) error {
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal status: %w", err)
	}

	if err := os.WriteFile(r.outputPath, data, 0644); err != nil {
		return fmt.Errorf("write status file: %w", err)
	}

	return nil
}
