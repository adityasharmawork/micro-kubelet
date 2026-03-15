package reconciler

import (
	"context"
	"log/slog"

	"github.com/adityasharmawork/micro-kubelet/internal/podspec"
	"github.com/adityasharmawork/micro-kubelet/internal/runtime"
)

// Reconciler compares desired state against actual state and produces actions.
// This is analogous to kubelet's syncPod logic.
type Reconciler struct {
	runtime runtime.ContainerRuntime
	logger  *slog.Logger
}

// NewReconciler creates a new Reconciler.
func NewReconciler(rt runtime.ContainerRuntime, logger *slog.Logger) *Reconciler {
	return &Reconciler{runtime: rt, logger: logger}
}

// ComputeActions is a PURE FUNCTION: desired + actual -> actions.
// No side effects. This is the heart of level-triggered reconciliation.
//
// Diff algorithm:
//   - For each desired pod with no matching actual container → Create
//   - For each desired pod with matching container but wrong image → Update
//   - For each desired pod with matching container that exited → restart per policy
//   - For each actual container with no matching desired pod → Delete
func ComputeActions(desired []podspec.PodSpec, actual []runtime.ManagedContainer) []Action {
	var actions []Action

	// Index actual containers by pod name for O(1) lookup.
	actualByName := make(map[string]runtime.ManagedContainer)
	for _, mc := range actual {
		actualByName[mc.PodName] = mc
	}

	// Check each desired pod against actual state.
	for i := range desired {
		spec := &desired[i]
		mc, exists := actualByName[spec.Name]

		if !exists {
			// Pod doesn't exist at all — create it.
			actions = append(actions, Action{
				Type:    ActionCreate,
				PodName: spec.Name,
				Spec:    spec,
				Reason:  "pod not found, creating",
			})
			continue
		}

		// Pod exists — check if image matches.
		if mc.Image != spec.Image {
			actions = append(actions, Action{
				Type:        ActionUpdate,
				PodName:     spec.Name,
				Spec:        spec,
				ContainerID: mc.ID,
				Reason:      "image changed from " + mc.Image + " to " + spec.Image,
			})
			continue
		}

		// Image matches — check container state.
		if mc.State != "running" {
			// Container exited — decide based on restart policy.
			switch spec.RestartPolicy {
			case podspec.RestartAlways:
				actions = append(actions, Action{
					Type:        ActionUpdate,
					PodName:     spec.Name,
					Spec:        spec,
					ContainerID: mc.ID,
					Reason:      "container exited, restartPolicy=Always",
				})
			case podspec.RestartOnFailure:
				if mc.ExitCode != 0 {
					actions = append(actions, Action{
						Type:        ActionUpdate,
						PodName:     spec.Name,
						Spec:        spec,
						ContainerID: mc.ID,
						Reason:      "container failed (exit code non-zero), restartPolicy=OnFailure",
					})
				}
				// Exit code 0 with OnFailure — do nothing (job completed successfully).
			case podspec.RestartNever:
				// Do nothing — pod completed and should stay stopped.
			}
			continue
		}

		// Container is running with correct image — nothing to do.
	}

	// Check for orphan containers (actual containers with no desired pod).
	desiredNames := make(map[string]bool)
	for _, spec := range desired {
		desiredNames[spec.Name] = true
	}
	for _, mc := range actual {
		if !desiredNames[mc.PodName] {
			actions = append(actions, Action{
				Type:        ActionDelete,
				PodName:     mc.PodName,
				ContainerID: mc.ID,
				Reason:      "pod removed from desired state",
			})
		}
	}

	return actions
}

// ExecuteActions applies the computed actions via the runtime.
// Each action is independent — a failure in one does not stop others.
func (r *Reconciler) ExecuteActions(ctx context.Context, actions []Action) []ActionResult {
	results := make([]ActionResult, 0, len(actions))

	for _, action := range actions {
		result := ActionResult{Action: action}

		r.logger.Info("executing action",
			"type", action.Type.String(),
			"pod", action.PodName,
			"reason", action.Reason,
		)

		switch action.Type {
		case ActionCreate:
			_, err := r.runtime.CreateAndStartContainer(ctx, *action.Spec)
			result.Success = err == nil
			result.Error = err

		case ActionDelete:
			err := r.runtime.StopAndRemoveContainer(ctx, action.ContainerID)
			result.Success = err == nil
			result.Error = err

		case ActionUpdate:
			// Update = delete old + create new.
			if err := r.runtime.StopAndRemoveContainer(ctx, action.ContainerID); err != nil {
				r.logger.Warn("failed to remove old container during update",
					"pod", action.PodName, "error", err)
				// Continue with create anyway — CreateAndStartContainer handles name conflicts.
			}
			_, err := r.runtime.CreateAndStartContainer(ctx, *action.Spec)
			result.Success = err == nil
			result.Error = err
		}

		if result.Error != nil {
			r.logger.Error("action failed",
				"type", action.Type.String(),
				"pod", action.PodName,
				"error", result.Error,
			)
		}

		results = append(results, result)
	}

	return results
}
