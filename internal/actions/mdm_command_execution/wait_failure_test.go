// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_command_execution

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
)

func pendingExecution() *client.MdmCommandExecution {
	return &client.MdmCommandExecution{ID: "EXEC1", Attributes: client.MdmCommandExecutionAttributes{PerDeviceStatus: []client.MdmPerDeviceStatus{
		{SerialNumber: "A1", Status: client.MdmCommandStatusAcknowledged},
		{SerialNumber: "B2", Status: client.MdmCommandStatusPending},
	}}}
}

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
		{"deadline", live, fmt.Errorf("waiting for command execution EXEC1: %w", context.DeadlineExceeded), "Command Execution Timed Out", []string{"Waited 1m0s", "EXEC1", "Still pending: B2", "axm_mdm_command_execution data source"}, []string{"canceled", "A1"}},
		{"canceled by the user", canceled, fmt.Errorf("waiting for command execution EXEC1: %w", context.Canceled), "Command Execution Canceled", []string{"canceled", "EXEC1", "Still pending: B2", "axm_mdm_command_execution data source"}, []string{"Waited", "Timed Out"}},
		{"plain error after the deadline passed", expired, errors.New("checking command execution EXEC1: rate: Wait(n=1) would exceed context deadline"), "Command Execution Timed Out", []string{"Still pending: B2"}, nil},
		{"status unreadable", live, errors.New("checking command execution EXEC1: 500 Internal Server Error"), "Command Execution Failed", []string{"EXEC1", "500 Internal Server Error"}, []string{"Timed Out"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary, detail := waitFailure(tc.ctx, tc.err, time.Minute, client.MdmCommandEnableLostMode, "EXEC1", pendingExecution())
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
