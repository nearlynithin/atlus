package worker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	MaxAttempts     = 5
	DefaultLease    = 2 * time.Minute
	initialRetryGap = 5 * time.Second
	maxRetryGap     = 5 * time.Minute
)

var (
	ErrAlreadyReady       = errors.New("assignment is already ready")
	ErrLeaseHeld          = errors.New("assignment lease is held")
	ErrRetryScheduled     = errors.New("assignment retry scheduled")
	ErrAssignmentNotFound = errors.New("assignment not found")
	ErrStaleAttempt       = errors.New("assignment attempt is stale")
)

type Job struct {
	AssignmentID int64
	GithubID     int64
	LevelID      int
	Seed         int64
	Attempts     int
	Language     string
	SourceCode   string
	Config       json.RawMessage
}

type Result struct {
	Input  string
	Output string
}

type Runner interface {
	Run(ctx context.Context, job Job) (Result, error)
}

type AssignmentStore interface {
	Claim(ctx context.Context, assignmentID int64, lease time.Duration) (Job, error)
	Complete(ctx context.Context, assignmentID int64, attempt int, result Result) error
	Retry(ctx context.Context, assignmentID int64, attempt int, cause error, delay time.Duration) error
	Fail(ctx context.Context, assignmentID int64, attempt int, cause error) error
}

func Process(ctx context.Context, assignmentID int64, store AssignmentStore, runner Runner) error {
	job, err := store.Claim(ctx, assignmentID, DefaultLease)
	if err != nil {
		return err
	}

	result, err := runner.Run(ctx, job)
	if err != nil {
		if job.Attempts >= MaxAttempts {
			if failErr := store.Fail(ctx, assignmentID, job.Attempts, err); failErr != nil {
				return failErr
			}
			return nil
		}
		if retryErr := store.Retry(ctx, assignmentID, job.Attempts, err, retryDelay(job.Attempts)); retryErr != nil {
			return retryErr
		}
		return ErrRetryScheduled
	}

	if strings.TrimSpace(result.Input) == "" || strings.TrimSpace(result.Output) == "" {
		if failErr := store.Fail(ctx, assignmentID, job.Attempts, errors.New("generator returned empty input or output")); failErr != nil {
			return failErr
		}
		return nil
	}

	if err := store.Complete(ctx, assignmentID, job.Attempts, result); err != nil {
		if errors.Is(err, ErrAlreadyReady) {
			return nil
		}
		return err
	}
	return nil
}

func retryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	delay := initialRetryGap << (attempt - 1)
	if delay > maxRetryGap {
		return maxRetryGap
	}
	return delay
}
