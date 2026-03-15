package controller

import (
	"context"
	"log/slog"
	"time"

	"github.com/adityasharmawork/micro-kubelet/internal/podspec"
	"github.com/adityasharmawork/micro-kubelet/internal/reconciler"
	"github.com/adityasharmawork/micro-kubelet/internal/runtime"
	"github.com/adityasharmawork/micro-kubelet/internal/status"
)

// SyncLoop is the main control loop, analogous to kubelet's syncLoop.
// It periodically reads desired state, observes actual state, computes
// the diff, and executes actions to reconcile.
type SyncLoop struct {
	reconciler     *reconciler.Reconciler
	runtime        runtime.ContainerRuntime
	statusReporter *status.Reporter
	stateFilePath  string
	interval       time.Duration
	logger         *slog.Logger
}

// NewSyncLoop creates a new SyncLoop.
func NewSyncLoop(
	rec *reconciler.Reconciler,
	rt runtime.ContainerRuntime,
	statusReporter *status.Reporter,
	stateFilePath string,
	interval time.Duration,
	logger *slog.Logger,
) *SyncLoop {
	return &SyncLoop{
		reconciler:     rec,
		runtime:        rt,
		statusReporter: statusReporter,
		stateFilePath:  stateFilePath,
		interval:       interval,
		logger:         logger,
	}
}

// Run starts the reconciliation loop. It blocks until ctx is cancelled.
func (s *SyncLoop) Run(ctx context.Context) error {
	s.logger.Info("starting sync loop", "interval", s.interval, "stateFile", s.stateFilePath)

	// Run immediately on start, then on each tick.
	s.syncIteration(ctx)

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("sync loop stopped")
			return ctx.Err()
		case <-ticker.C:
			s.syncIteration(ctx)
		}
	}
}

// syncIteration performs one full reconciliation cycle.
func (s *SyncLoop) syncIteration(ctx context.Context) {
	s.logger.Info("--- sync iteration starting ---")

	// Step 1: Check runtime health.
	if err := s.runtime.Ping(ctx); err != nil {
		s.logger.Error("container runtime unreachable", "error", err)
		s.reportError("container runtime unreachable: " + err.Error())
		return
	}

	// Step 2: Read desired state.
	desired, err := podspec.LoadDesiredState(s.stateFilePath)
	if err != nil {
		s.logger.Error("failed to load desired state", "error", err)
		s.reportError("failed to load desired state: " + err.Error())
		return
	}

	// Step 3: Observe actual state.
	actual, err := s.runtime.ListManagedContainers(ctx)
	if err != nil {
		s.logger.Error("failed to list managed containers", "error", err)
		s.reportError("failed to list managed containers: " + err.Error())
		return
	}

	// Step 4: Compute diff.
	actions := reconciler.ComputeActions(desired.Pods, actual)

	if len(actions) == 0 {
		s.logger.Info("cluster is healthy, no actions needed",
			"desiredPods", len(desired.Pods),
			"actualContainers", len(actual),
		)
	} else {
		s.logger.Info("reconciliation needed",
			"actions", len(actions),
			"desiredPods", len(desired.Pods),
			"actualContainers", len(actual),
		)
	}

	// Step 5: Execute actions.
	results := s.reconciler.ExecuteActions(ctx, actions)

	// Step 6: Report status.
	s.reportStatus(desired.Pods, actual, results)
}

// reportStatus writes the current status to the status file.
func (s *SyncLoop) reportStatus(desired []podspec.PodSpec, actual []runtime.ManagedContainer, results []reconciler.ActionResult) {
	// Build a map of actual containers by pod name for status lookup.
	actualByName := make(map[string]runtime.ManagedContainer)
	for _, mc := range actual {
		actualByName[mc.PodName] = mc
	}

	// Track which actions failed.
	failedPods := make(map[string]bool)
	for _, r := range results {
		if !r.Success {
			failedPods[r.Action.PodName] = true
		}
	}

	podStatuses := make([]status.PodStatus, 0, len(desired))
	for _, spec := range desired {
		ps := status.PodStatus{
			Name:  spec.Name,
			Image: spec.Image,
		}

		mc, exists := actualByName[spec.Name]
		if !exists {
			if failedPods[spec.Name] {
				ps.Phase = "Failed"
			} else {
				ps.Phase = "Pending"
			}
		} else {
			ps.ContainerID = mc.ID
			if len(ps.ContainerID) > 12 {
				ps.ContainerID = ps.ContainerID[:12]
			}
			switch mc.State {
			case "running":
				ps.Phase = "Running"
				ps.Ready = true
			case "exited":
				if mc.ExitCode == 0 {
					ps.Phase = "Succeeded"
				} else {
					ps.Phase = "Failed"
				}
			default:
				ps.Phase = "Unknown"
			}
		}

		podStatuses = append(podStatuses, ps)
	}

	nodeStatus := status.NodeStatus{
		LastSync:    time.Now(),
		Healthy:     len(failedPods) == 0,
		PodStatuses: podStatuses,
	}

	if err := s.statusReporter.Report(nodeStatus); err != nil {
		s.logger.Error("failed to write status report", "error", err)
	}
}

// reportError writes an error status when the sync iteration fails early.
func (s *SyncLoop) reportError(errMsg string) {
	nodeStatus := status.NodeStatus{
		LastSync: time.Now(),
		Healthy:  false,
		Error:    errMsg,
	}
	if err := s.statusReporter.Report(nodeStatus); err != nil {
		s.logger.Error("failed to write error status report", "error", err)
	}
}
