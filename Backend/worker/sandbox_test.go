package worker_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sceptix-club/atlus/Backend/worker"
)

func fakeSandbox(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "sandbox")
	script := "#!/bin/sh\ncat >/dev/null\nprintf '%s\\n' '" + body + "'\n"
	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	return path
}

func testJob() worker.Job {
	return worker.Job{
		AssignmentID: 1,
		GithubID:     2,
		LevelID:      3,
		Seed:         4,
		Language:     "python",
		SourceCode:   "print(1)",
		Config:       []byte(`{"n":1}`),
	}
}

func TestGawkerRunnerSuccess(t *testing.T) {
	bin := fakeSandbox(t, `{"job_id":"1","stdout":"{\"input\":\"in\",\"output\":\"out\"}","stderr":"","error":""}`)
	runner := &worker.GawkerRunner{Binary: bin, Timeout: time.Second}

	result, err := runner.Run(context.Background(), testJob())
	if err != nil {
		t.Fatal(err)
	}
	if result.Input != "in" || result.Output != "out" {
		t.Fatalf("result = %+v", result)
	}
}

func TestGawkerRunnerSandboxError(t *testing.T) {
	bin := fakeSandbox(t, `{"job_id":"1","stdout":"","stderr":"","error":"compile error"}`)
	runner := &worker.GawkerRunner{Binary: bin, Timeout: time.Second}

	_, err := runner.Run(context.Background(), testJob())
	if err == nil || !strings.Contains(err.Error(), "compile error") {
		t.Fatalf("error = %v", err)
	}
}

func TestGawkerRunnerInvalidGeneratorOutput(t *testing.T) {
	bin := fakeSandbox(t, `{"job_id":"1","stdout":"not-json","stderr":"","error":""}`)
	runner := &worker.GawkerRunner{Binary: bin, Timeout: time.Second}

	if _, err := runner.Run(context.Background(), testJob()); err == nil {
		t.Fatal("expected invalid output error")
	}
}

func TestGawkerRunnerEmptyOutput(t *testing.T) {
	bin := fakeSandbox(t, `{"job_id":"1","stdout":"{\"input\":\"\",\"output\":\"out\"}","stderr":"","error":""}`)
	runner := &worker.GawkerRunner{Binary: bin, Timeout: time.Second}

	if _, err := runner.Run(context.Background(), testJob()); err == nil {
		t.Fatal("expected empty input error")
	}
}

func TestGawkerRunnerTimeout(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sandbox")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec sleep 5\n"), 0755); err != nil {
		t.Fatal(err)
	}
	runner := &worker.GawkerRunner{Binary: bin, Timeout: 100 * time.Millisecond}

	if _, err := runner.Run(context.Background(), testJob()); err == nil {
		t.Fatal("expected timeout")
	}
}
