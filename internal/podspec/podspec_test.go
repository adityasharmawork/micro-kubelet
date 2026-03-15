package podspec

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "desired_state.json")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDesiredState_Valid(t *testing.T) {
	path := writeTestFile(t, `{
		"pods": [
			{"name": "web", "image": "nginx:latest"},
			{"name": "cache", "image": "redis:7-alpine", "restartPolicy": "OnFailure"}
		]
	}`)

	ds, err := LoadDesiredState(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ds.Pods) != 2 {
		t.Fatalf("expected 2 pods, got %d", len(ds.Pods))
	}

	// Check defaults were applied
	if ds.Pods[0].ImagePullPolicy != ImagePullIfNotPresent {
		t.Errorf("expected default imagePullPolicy IfNotPresent, got %q", ds.Pods[0].ImagePullPolicy)
	}
	if ds.Pods[0].RestartPolicy != RestartAlways {
		t.Errorf("expected default restartPolicy Always, got %q", ds.Pods[0].RestartPolicy)
	}

	// Check explicit value preserved
	if ds.Pods[1].RestartPolicy != RestartOnFailure {
		t.Errorf("expected restartPolicy OnFailure, got %q", ds.Pods[1].RestartPolicy)
	}
}

func TestLoadDesiredState_WithCommand(t *testing.T) {
	path := writeTestFile(t, `{
		"pods": [
			{"name": "job", "image": "alpine:latest", "command": ["sh", "-c", "echo hello"]}
		]
	}`)

	ds, err := LoadDesiredState(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ds.Pods[0].Command) != 3 {
		t.Fatalf("expected 3 command args, got %d", len(ds.Pods[0].Command))
	}
}

func TestLoadDesiredState_WithEnv(t *testing.T) {
	path := writeTestFile(t, `{
		"pods": [
			{"name": "app", "image": "myapp:latest", "env": {"PORT": "8080", "DEBUG": "true"}}
		]
	}`)

	ds, err := LoadDesiredState(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ds.Pods[0].Env["PORT"] != "8080" {
		t.Errorf("expected PORT=8080, got %q", ds.Pods[0].Env["PORT"])
	}
}

func TestLoadDesiredState_EmptyPods(t *testing.T) {
	path := writeTestFile(t, `{"pods": []}`)

	ds, err := LoadDesiredState(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ds.Pods) != 0 {
		t.Fatalf("expected 0 pods, got %d", len(ds.Pods))
	}
}

func TestLoadDesiredState_FileNotFound(t *testing.T) {
	_, err := LoadDesiredState("/nonexistent/path.json")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadDesiredState_MalformedJSON(t *testing.T) {
	path := writeTestFile(t, `{"pods": [{"name": "broken"`)

	_, err := LoadDesiredState(path)
	if err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}

func TestLoadDesiredState_EmptyName(t *testing.T) {
	path := writeTestFile(t, `{"pods": [{"name": "", "image": "nginx"}]}`)

	_, err := LoadDesiredState(path)
	if err == nil {
		t.Fatal("expected error for empty pod name")
	}
}

func TestLoadDesiredState_EmptyImage(t *testing.T) {
	path := writeTestFile(t, `{"pods": [{"name": "web", "image": ""}]}`)

	_, err := LoadDesiredState(path)
	if err == nil {
		t.Fatal("expected error for empty image")
	}
}

func TestLoadDesiredState_DuplicateNames(t *testing.T) {
	path := writeTestFile(t, `{
		"pods": [
			{"name": "web", "image": "nginx"},
			{"name": "web", "image": "apache"}
		]
	}`)

	_, err := LoadDesiredState(path)
	if err == nil {
		t.Fatal("expected error for duplicate pod names")
	}
}

func TestLoadDesiredState_InvalidImagePullPolicy(t *testing.T) {
	path := writeTestFile(t, `{
		"pods": [
			{"name": "web", "image": "nginx", "imagePullPolicy": "Sometimes"}
		]
	}`)

	_, err := LoadDesiredState(path)
	if err == nil {
		t.Fatal("expected error for invalid imagePullPolicy")
	}
}

func TestLoadDesiredState_InvalidRestartPolicy(t *testing.T) {
	path := writeTestFile(t, `{
		"pods": [
			{"name": "web", "image": "nginx", "restartPolicy": "Maybe"}
		]
	}`)

	_, err := LoadDesiredState(path)
	if err == nil {
		t.Fatal("expected error for invalid restartPolicy")
	}
}
