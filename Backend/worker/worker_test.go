package worker_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sceptix-club/atlus/Backend/worker"
)

type fakeStore struct {
	job         worker.Job
	claimErr    error
	completeErr error
	retryErr    error
	failErr     error

	completed bool
	retried   bool
	failed    bool
	claimCall int
}

func (f *fakeStore) Claim(context.Context, int64, time.Duration) (worker.Job, error) {
	f.claimCall++
	return f.job, f.claimErr
}

func (f *fakeStore) Complete(context.Context, int64, int, worker.Result) error {
	f.completed = true
	return f.completeErr
}

func (f *fakeStore) Retry(context.Context, int64, int, error, time.Duration) error {
	f.retried = true
	return f.retryErr
}

func (f *fakeStore) Fail(context.Context, int64, int, error) error {
	f.failed = true
	return f.failErr
}

type fakeRunner struct {
	result worker.Result
	err    error
	calls  int
}

func (f *fakeRunner) Run(context.Context, worker.Job) (worker.Result, error) {
	f.calls++
	return f.result, f.err
}

func validJob() worker.Job {
	return worker.Job{AssignmentID: 1, Attempts: 1}
}

func TestProcessAlreadyReady(t *testing.T) {
	store := &fakeStore{claimErr: worker.ErrAlreadyReady}
	runner := &fakeRunner{}

	err := worker.Process(context.Background(), 1, store, runner)
	if !errors.Is(err, worker.ErrAlreadyReady) {
		t.Fatalf("error = %v, want ErrAlreadyReady", err)
	}
	if runner.calls != 0 {
		t.Fatal("runner called for ready assignment")
	}
}

func TestProcessSuccess(t *testing.T) {
	store := &fakeStore{job: validJob()}
	runner := &fakeRunner{result: worker.Result{Input: "in", Output: "out"}}

	if err := worker.Process(context.Background(), 1, store, runner); err != nil {
		t.Fatal(err)
	}
	if !store.completed {
		t.Fatal("assignment was not completed")
	}
}

func TestProcessDuplicateCompletionIsSuccess(t *testing.T) {
	store := &fakeStore{job: validJob(), completeErr: worker.ErrAlreadyReady}
	runner := &fakeRunner{result: worker.Result{Input: "in", Output: "out"}}

	if err := worker.Process(context.Background(), 1, store, runner); err != nil {
		t.Fatal(err)
	}
}

func TestProcessTransientFailureSchedulesRetry(t *testing.T) {
	store := &fakeStore{job: validJob()}
	runner := &fakeRunner{err: errors.New("sandbox unavailable")}

	err := worker.Process(context.Background(), 1, store, runner)
	if !errors.Is(err, worker.ErrRetryScheduled) {
		t.Fatalf("error = %v, want ErrRetryScheduled", err)
	}
	if !store.retried {
		t.Fatal("assignment was not retried")
	}
	if store.failed {
		t.Fatal("transient failure was marked permanent")
	}
}

func TestProcessInvalidOutputFailsPermanently(t *testing.T) {
	store := &fakeStore{job: validJob()}
	runner := &fakeRunner{result: worker.Result{Input: "", Output: "out"}}

	if err := worker.Process(context.Background(), 1, store, runner); err != nil {
		t.Fatal(err)
	}
	if !store.failed {
		t.Fatal("invalid output was not marked failed")
	}
	if store.retried {
		t.Fatal("invalid output was retried")
	}
}

func TestProcessExhaustedRetriesFails(t *testing.T) {
	store := &fakeStore{job: worker.Job{AssignmentID: 1, Attempts: worker.MaxAttempts}}
	runner := &fakeRunner{err: errors.New("timeout")}

	if err := worker.Process(context.Background(), 1, store, runner); err != nil {
		t.Fatal(err)
	}
	if !store.failed {
		t.Fatal("exhausted assignment was not marked failed")
	}
}

func TestProcessHeldLease(t *testing.T) {
	store := &fakeStore{claimErr: worker.ErrLeaseHeld}
	runner := &fakeRunner{}

	err := worker.Process(context.Background(), 1, store, runner)
	if !errors.Is(err, worker.ErrLeaseHeld) {
		t.Fatalf("error = %v, want ErrLeaseHeld", err)
	}
	if runner.calls != 0 {
		t.Fatal("runner called for held lease")
	}
}

func TestProcessMissingAssignment(t *testing.T) {
	store := &fakeStore{claimErr: worker.ErrAssignmentNotFound}
	runner := &fakeRunner{}

	err := worker.Process(context.Background(), 1, store, runner)
	if !errors.Is(err, worker.ErrAssignmentNotFound) {
		t.Fatalf("error = %v, want ErrAssignmentNotFound", err)
	}
}
