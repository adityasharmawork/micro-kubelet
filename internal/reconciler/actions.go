package reconciler

import "github.com/adityasharmawork/micro-kubelet/internal/podspec"

// ActionType represents what the reconciler decided to do.
type ActionType int

const (
	ActionCreate ActionType = iota
	ActionDelete
	ActionUpdate // image changed — requires delete old + create new
)

func (a ActionType) String() string {
	switch a {
	case ActionCreate:
		return "Create"
	case ActionDelete:
		return "Delete"
	case ActionUpdate:
		return "Update"
	default:
		return "Unknown"
	}
}

// Action represents a single reconciliation action.
type Action struct {
	Type        ActionType
	PodName     string
	Spec        *podspec.PodSpec // non-nil for Create/Update
	ContainerID string           // non-empty for Delete/Update
	Reason      string           // human-readable reason for logging
}

// ActionResult tracks the outcome of executing an action.
type ActionResult struct {
	Action  Action
	Success bool
	Error   error
}
