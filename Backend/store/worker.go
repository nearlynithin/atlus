package store

import (
	"context"
	"errors"
	"time"

	pgx "github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sceptix-club/atlus/Backend/worker"
)

type WorkerStore struct {
	DB *pgxpool.Pool
}

func (s *WorkerStore) Claim(ctx context.Context, assignmentID int64, lease time.Duration) (worker.Job, error) {
	var job worker.Job
	err := s.DB.QueryRow(ctx, `
		UPDATE assignments a
		SET status = 'processing',
		    lease_until = NOW() + make_interval(secs => $2),
		    attempts = a.attempts + 1
		FROM puzzle_versions pv
		WHERE a.id = $1
		  AND a.puzzle_version_id = pv.id
		  AND (a.status = 'pending' OR (a.status = 'processing' AND a.lease_until < NOW()))
		RETURNING a.github_id, pv.level_id, a.seed, a.attempts,
		          pv.language, pv.source_code, pv.config
	`, assignmentID, lease.Seconds()).Scan(
		&job.GithubID,
		&job.LevelID,
		&job.Seed,
		&job.Attempts,
		&job.Language,
		&job.SourceCode,
		&job.Config,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		var status string
		var leaseActive bool
		lookupErr := s.DB.QueryRow(ctx, `
			SELECT status, (status = 'processing' AND lease_until >= NOW())
			FROM assignments
			WHERE id = $1
		`, assignmentID).Scan(&status, &leaseActive)
		if errors.Is(lookupErr, pgx.ErrNoRows) {
			return worker.Job{}, worker.ErrAssignmentNotFound
		}
		if lookupErr != nil {
			return worker.Job{}, lookupErr
		}
		switch {
		case status == "ready":
			return worker.Job{}, worker.ErrAlreadyReady
		case status == "processing" && leaseActive:
			return worker.Job{}, worker.ErrLeaseHeld
		default:
			return worker.Job{}, worker.ErrAssignmentNotFound
		}
	}
	if err != nil {
		return worker.Job{}, err
	}
	job.AssignmentID = assignmentID
	return job, nil
}

func (s *WorkerStore) Complete(ctx context.Context, assignmentID int64, attempt int, result worker.Result) error {
	tag, err := s.DB.Exec(ctx, `
		UPDATE assignments
		SET status = 'ready',
		    input = $2,
		    expected_output = $3,
		    ready_at = NOW(),
		    lease_until = NULL,
		    last_error = NULL
		WHERE id = $1 AND attempts = $4 AND status = 'processing'
	`, assignmentID, result.Input, result.Output, attempt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	if err := s.DB.QueryRow(ctx, `SELECT status FROM assignments WHERE id = $1`, assignmentID).Scan(&status); err != nil {
		return err
	}
	if status == "ready" {
		return worker.ErrAlreadyReady
	}
	return worker.ErrStaleAttempt
}

func (s *WorkerStore) Retry(ctx context.Context, assignmentID int64, attempt int, cause error, delay time.Duration) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE assignments
		SET status = 'pending', lease_until = NULL, last_error = $2
		WHERE id = $1 AND attempts = $3 AND status = 'processing'
	`, assignmentID, cause.Error(), attempt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM assignments WHERE id = $1`, assignmentID).Scan(&status); err != nil {
			return err
		}
		if status == "ready" {
			return worker.ErrAlreadyReady
		}
		return worker.ErrStaleAttempt
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox (assignment_id, status, available_at, last_error)
		VALUES ($1, 'pending', NOW() + make_interval(secs => $2), $3)
		ON CONFLICT (assignment_id) DO UPDATE SET
			status = 'pending',
			available_at = EXCLUDED.available_at,
			last_error = EXCLUDED.last_error,
			claimed_at = NULL,
			published_at = NULL
	`, assignmentID, delay.Seconds(), cause.Error()); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (s *WorkerStore) Fail(ctx context.Context, assignmentID int64, attempt int, cause error) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE assignments
		SET status = 'failed', lease_until = NULL, last_error = $2
		WHERE id = $1 AND attempts = $3 AND status = 'processing'
	`, assignmentID, cause.Error(), attempt)
	return err
}
