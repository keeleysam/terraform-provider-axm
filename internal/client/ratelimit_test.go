// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

// TestWaitForRateLimitDeadline covers rate.Limiter.Wait refusing a wait that would pass the context's deadline: it returns a plain error while ctx.Err() is still nil, so waitForRateLimit has to report it as context.DeadlineExceeded for callers that check with errors.Is.
func TestWaitForRateLimitDeadline(t *testing.T) {
	limiter := rate.NewLimiter(rate.Every(time.Hour), 1)
	limiter.Allow()
	c := &Client{limiter: limiter}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	err := c.waitForRateLimit(ctx)
	if err == nil {
		t.Fatal("expected an error: the next token is an hour away and the deadline a minute")
	}
	if ctx.Err() != nil {
		t.Fatalf("the context should still be live, got %v", ctx.Err())
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected errors.Is(err, context.DeadlineExceeded), got %v", err)
	}

	canceled, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if err := c.waitForRateLimit(canceled); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled context should give context.Canceled, got %v", err)
	}
}
