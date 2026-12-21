package main

// 1.202: bhejne ki hadd. Jab cloud kuch na kahe to button hamesha ke liye
// "Sending..." par nahi baith sakta.

import (
	"testing"
	"time"
)

func TestPushThatNeverAnswersIsStopped(t *testing.T) {
	start := time.Now()
	err := runBounded(150*time.Millisecond, func() error {
		time.Sleep(5 * time.Second)
		return nil
	})
	if err == nil {
		t.Fatal("a send that never answers was not stopped")
	}
	if err != errPushTimeout {
		t.Fatalf("the stop did not carry the plain message: %v", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("it waited %v, far past the deadline", took)
	}
}

func TestPushThatFinishesIsNotReportedAsFailed(t *testing.T) {
	if err := runBounded(2*time.Second, func() error { return nil }); err != nil {
		t.Fatalf("a send that finished was reported as failed: %v", err)
	}
}
