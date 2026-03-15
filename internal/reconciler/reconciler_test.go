package reconciler

import (
	"testing"

	"github.com/adityasharmawork/micro-kubelet/internal/podspec"
	"github.com/adityasharmawork/micro-kubelet/internal/runtime"
)

func TestComputeActions_NoChanges(t *testing.T) {
	desired := []podspec.PodSpec{
		{Name: "web", Image: "nginx:latest", RestartPolicy: podspec.RestartAlways},
	}
	actual := []runtime.ManagedContainer{
		{ID: "abc123", PodName: "web", Image: "nginx:latest", State: "running"},
	}

	actions := ComputeActions(desired, actual)
	if len(actions) != 0 {
		t.Errorf("expected 0 actions, got %d: %+v", len(actions), actions)
	}
}

func TestComputeActions_CreateNew(t *testing.T) {
	desired := []podspec.PodSpec{
		{Name: "web", Image: "nginx:latest"},
	}
	var actual []runtime.ManagedContainer

	actions := ComputeActions(desired, actual)
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Type != ActionCreate {
		t.Errorf("expected ActionCreate, got %s", actions[0].Type)
	}
	if actions[0].PodName != "web" {
		t.Errorf("expected pod name 'web', got %q", actions[0].PodName)
	}
}

func TestComputeActions_DeleteOrphan(t *testing.T) {
	var desired []podspec.PodSpec
	actual := []runtime.ManagedContainer{
		{ID: "abc123", PodName: "old-pod", Image: "nginx:latest", State: "running"},
	}

	actions := ComputeActions(desired, actual)
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Type != ActionDelete {
		t.Errorf("expected ActionDelete, got %s", actions[0].Type)
	}
	if actions[0].ContainerID != "abc123" {
		t.Errorf("expected container ID 'abc123', got %q", actions[0].ContainerID)
	}
}

func TestComputeActions_ImageChanged(t *testing.T) {
	desired := []podspec.PodSpec{
		{Name: "web", Image: "nginx:alpine"},
	}
	actual := []runtime.ManagedContainer{
		{ID: "abc123", PodName: "web", Image: "nginx:latest", State: "running"},
	}

	actions := ComputeActions(desired, actual)
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Type != ActionUpdate {
		t.Errorf("expected ActionUpdate, got %s", actions[0].Type)
	}
}

func TestComputeActions_ExitedRestartAlways(t *testing.T) {
	desired := []podspec.PodSpec{
		{Name: "web", Image: "nginx:latest", RestartPolicy: podspec.RestartAlways},
	}
	actual := []runtime.ManagedContainer{
		{ID: "abc123", PodName: "web", Image: "nginx:latest", State: "exited", ExitCode: 0},
	}

	actions := ComputeActions(desired, actual)
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Type != ActionUpdate {
		t.Errorf("expected ActionUpdate (restart), got %s", actions[0].Type)
	}
}

func TestComputeActions_ExitedRestartNever(t *testing.T) {
	desired := []podspec.PodSpec{
		{Name: "job", Image: "alpine:latest", RestartPolicy: podspec.RestartNever},
	}
	actual := []runtime.ManagedContainer{
		{ID: "abc123", PodName: "job", Image: "alpine:latest", State: "exited", ExitCode: 0},
	}

	actions := ComputeActions(desired, actual)
	if len(actions) != 0 {
		t.Errorf("expected 0 actions for RestartNever with exited container, got %d", len(actions))
	}
}

func TestComputeActions_ExitedOnFailure_Success(t *testing.T) {
	desired := []podspec.PodSpec{
		{Name: "job", Image: "alpine:latest", RestartPolicy: podspec.RestartOnFailure},
	}
	actual := []runtime.ManagedContainer{
		{ID: "abc123", PodName: "job", Image: "alpine:latest", State: "exited", ExitCode: 0},
	}

	actions := ComputeActions(desired, actual)
	if len(actions) != 0 {
		t.Errorf("expected 0 actions for OnFailure with exit code 0, got %d", len(actions))
	}
}

func TestComputeActions_ExitedOnFailure_Failure(t *testing.T) {
	desired := []podspec.PodSpec{
		{Name: "job", Image: "alpine:latest", RestartPolicy: podspec.RestartOnFailure},
	}
	actual := []runtime.ManagedContainer{
		{ID: "abc123", PodName: "job", Image: "alpine:latest", State: "exited", ExitCode: 1},
	}

	actions := ComputeActions(desired, actual)
	if len(actions) != 1 {
		t.Fatalf("expected 1 action for OnFailure with exit code 1, got %d", len(actions))
	}
	if actions[0].Type != ActionUpdate {
		t.Errorf("expected ActionUpdate (restart), got %s", actions[0].Type)
	}
}

func TestComputeActions_MultipleChanges(t *testing.T) {
	desired := []podspec.PodSpec{
		{Name: "web", Image: "nginx:latest"},       // exists and running — no action
		{Name: "cache", Image: "redis:7-alpine"},    // doesn't exist — create
		{Name: "app", Image: "myapp:v2"},            // exists but wrong image — update
	}
	actual := []runtime.ManagedContainer{
		{ID: "id1", PodName: "web", Image: "nginx:latest", State: "running"},
		{ID: "id2", PodName: "app", Image: "myapp:v1", State: "running"},
		{ID: "id3", PodName: "old", Image: "legacy:latest", State: "running"}, // orphan — delete
	}

	actions := ComputeActions(desired, actual)
	if len(actions) != 3 {
		t.Fatalf("expected 3 actions, got %d: %+v", len(actions), actions)
	}

	// Verify we have one of each type.
	types := make(map[ActionType]int)
	for _, a := range actions {
		types[a.Type]++
	}
	if types[ActionCreate] != 1 {
		t.Errorf("expected 1 create, got %d", types[ActionCreate])
	}
	if types[ActionUpdate] != 1 {
		t.Errorf("expected 1 update, got %d", types[ActionUpdate])
	}
	if types[ActionDelete] != 1 {
		t.Errorf("expected 1 delete, got %d", types[ActionDelete])
	}
}

func TestComputeActions_EmptyDesired_DeletesAll(t *testing.T) {
	var desired []podspec.PodSpec
	actual := []runtime.ManagedContainer{
		{ID: "id1", PodName: "web", Image: "nginx:latest", State: "running"},
		{ID: "id2", PodName: "cache", Image: "redis:latest", State: "running"},
	}

	actions := ComputeActions(desired, actual)
	if len(actions) != 2 {
		t.Fatalf("expected 2 delete actions, got %d", len(actions))
	}
	for _, a := range actions {
		if a.Type != ActionDelete {
			t.Errorf("expected ActionDelete, got %s", a.Type)
		}
	}
}

func TestComputeActions_EmptyActual_CreatesAll(t *testing.T) {
	desired := []podspec.PodSpec{
		{Name: "web", Image: "nginx:latest"},
		{Name: "cache", Image: "redis:latest"},
		{Name: "job", Image: "alpine:latest"},
	}
	var actual []runtime.ManagedContainer

	actions := ComputeActions(desired, actual)
	if len(actions) != 3 {
		t.Fatalf("expected 3 create actions, got %d", len(actions))
	}
	for _, a := range actions {
		if a.Type != ActionCreate {
			t.Errorf("expected ActionCreate, got %s", a.Type)
		}
	}
}

func TestComputeActions_BothEmpty(t *testing.T) {
	actions := ComputeActions(nil, nil)
	if len(actions) != 0 {
		t.Errorf("expected 0 actions for empty state, got %d", len(actions))
	}
}
