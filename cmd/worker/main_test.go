package main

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
}

func (f *fakeStore) Claim(context.Context, int64, time.Duration) (worker.Job, error) {
	return f.job, f.claimErr
}

func (f *fakeStore) Complete(context.Context, int64, int, worker.Result) error {
	return f.completeErr
}

func (f *fakeStore) Retry(context.Context, int64, int, error, time.Duration) error {
	return nil
}

func (f *fakeStore) Fail(context.Context, int64, int, error) error {
	return nil
}

type fakeRunner struct {
	result worker.Result
	err    error
}

func (f *fakeRunner) Run(context.Context, worker.Job) (worker.Result, error) {
	return f.result, f.err
}

type ackNack struct {
	ack       bool
	nack      bool
	requeue   bool
	nackCalls int
}

func (a *ackNack) Ack(bool) error {
	a.ack = true
	return nil
}

func (a *ackNack) Nack(_, requeue bool) error {
	a.nack = true
	a.requeue = requeue
	a.nackCalls++
	return nil
}

func TestHandleMalformedMessageNacksToDLQ(t *testing.T) {
	an := &ackNack{}
	handle(context.Background(), []byte(`{`), &fakeStore{}, &fakeRunner{}, an.Ack, an.Nack)
	if !an.nack || an.requeue {
		t.Fatalf("ack=%v nack=%v requeue=%v", an.ack, an.nack, an.requeue)
	}
}

func TestHandleSuccessAcks(t *testing.T) {
	an := &ackNack{}
	store := &fakeStore{job: worker.Job{AssignmentID: 1, Attempts: 1}}
	runner := &fakeRunner{result: worker.Result{Input: "in", Output: "out"}}
	handle(context.Background(), []byte(`{"assignment_id":1}`), store, runner, an.Ack, an.Nack)
	if !an.ack {
		t.Fatal("message was not acked")
	}
}

func TestHandleTransientErrorRequeues(t *testing.T) {
	an := &ackNack{}
	store := &fakeStore{claimErr: errors.New("database unavailable")}
	handle(context.Background(), []byte(`{"assignment_id":1}`), store, &fakeRunner{}, an.Ack, an.Nack)
	if !an.nack || !an.requeue {
		t.Fatalf("ack=%v nack=%v requeue=%v", an.ack, an.nack, an.requeue)
	}
}

func TestHandleScheduledRetryAcks(t *testing.T) {
	an := &ackNack{}
	store := &fakeStore{claimErr: worker.ErrRetryScheduled}
	handle(context.Background(), []byte(`{"assignment_id":1}`), store, &fakeRunner{}, an.Ack, an.Nack)
	if !an.ack || an.nack {
		t.Fatalf("ack=%v nack=%v", an.ack, an.nack)
	}
}

func TestHandleStaleAttemptAcks(t *testing.T) {
	an := &ackNack{}
	store := &fakeStore{job: worker.Job{AssignmentID: 1, Attempts: 1}, completeErr: worker.ErrStaleAttempt}
	runner := &fakeRunner{result: worker.Result{Input: "in", Output: "out"}}
	handle(context.Background(), []byte(`{"assignment_id":1}`), store, runner, an.Ack, an.Nack)
	if !an.ack || an.nack {
		t.Fatalf("ack=%v nack=%v", an.ack, an.nack)
	}
}
