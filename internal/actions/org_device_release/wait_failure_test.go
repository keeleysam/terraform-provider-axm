// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_release

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestWaitFailure(t *testing.T) {
	live := context.Background()
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	for _, tc := range []struct {
		name        string
		ctx         context.Context
		err         error
		summary     string
		mustHave    []string
		mustNotHave []string
	}{
		{"deadline", live, fmt.Errorf("waiting for organization device activity ACT1: %w", context.DeadlineExceeded), "Release Timed Out", []string{"Waited 1m0s", "ACT1", "A1, B2", "axm_org_device_activity data source", "cannot be undone"}, []string{"canceled"}},
		{"canceled by the user", canceled, fmt.Errorf("waiting for organization device activity ACT1: %w", context.Canceled), "Release Canceled", []string{"canceled", "ACT1", "A1, B2", "axm_org_device_activity data source", "cannot be undone"}, []string{"Waited", "Timed Out"}},
		{"plain error after the deadline passed", expired, errors.New("checking organization device activity ACT1: rate: Wait(n=1) would exceed context deadline"), "Release Timed Out", []string{"ACT1", "A1, B2"}, nil},
		{"status unreadable", live, errors.New("checking organization device activity ACT1: 500 Internal Server Error"), "Release Failed", []string{"ACT1", "500 Internal Server Error", "A1, B2"}, []string{"Timed Out"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary, detail := waitFailure(tc.ctx, tc.err, time.Minute, "ACT1", []string{"A1", "B2"})
			if summary != tc.summary {
				t.Errorf("expected summary %q, got %q (%s)", tc.summary, summary, detail)
			}
			for _, want := range tc.mustHave {
				if !strings.Contains(detail, want) {
					t.Errorf("expected %q in %q", want, detail)
				}
			}
			for _, unwanted := range tc.mustNotHave {
				if strings.Contains(detail, unwanted) {
					t.Errorf("did not expect %q in %q", unwanted, detail)
				}
			}
		})
	}
}
