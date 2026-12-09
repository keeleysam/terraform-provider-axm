// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// maxMigrationDeadline is how far ahead Apple accepts an MDM migration deadline.
const maxMigrationDeadline = 90 * 24 * time.Hour

// migrationDeadlineValidator requires an RFC 3339 timestamp at most 90 days from now. Past deadlines are allowed: Apple enforces them at once, and a deadline kept after a migration finished is in the past.
type migrationDeadlineValidator struct {
	now func() time.Time
}

// validMigrationDeadline returns the mdm_migration_deadline validator.
func validMigrationDeadline() validator.String {
	return migrationDeadlineValidator{now: time.Now}
}

func (v migrationDeadlineValidator) Description(_ context.Context) string {
	return "string must be an RFC 3339 timestamp at most 90 days in the future"
}

func (v migrationDeadlineValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v migrationDeadlineValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid RFC 3339 timestamp", fmt.Sprintf("%q is not a valid RFC 3339 timestamp, for example 2027-03-01T17:00:00Z: %v", value, err))
		return
	}
	if limit := v.now().Add(maxMigrationDeadline); t.After(limit) {
		resp.Diagnostics.AddAttributeError(req.Path, "MDM migration deadline too far ahead", fmt.Sprintf("%q is more than 90 days from now. Apple accepts a migration deadline at most 90 days in the future, currently up to %s.", value, limit.UTC().Format(time.RFC3339)))
	}
}

/*
deadlineWarning explains what Apple does with a migration deadline that is about to be sent when it is in the past, or earlier than the deadline already sent: the device honors it without letting the user postpone the migration. prior is the deadline in state, empty at create. It returns empty strings when there is nothing to warn about or a value does not parse (the validator reports those).
*/
func deadlineWarning(planned, prior string, now time.Time) (summary, detail string) {
	t, err := time.Parse(time.RFC3339, planned)
	if err != nil {
		return "", ""
	}
	if !t.After(now) {
		return "MDM migration deadline is in the past", fmt.Sprintf("mdm_migration_deadline %q is in the past, so the device migrates as soon as it gets the request and the user cannot postpone it. On iOS and iPadOS the device restarts; on macOS the user gets a prompt that cannot be dismissed.", planned)
	}
	if p, err := time.Parse(time.RFC3339, prior); err == nil && t.Before(p) {
		return "MDM migration deadline moved earlier", fmt.Sprintf("mdm_migration_deadline moves from %q to the earlier %q. Apple makes the device honor an earlier deadline without letting the user postpone the migration.", prior, planned)
	}
	return "", ""
}

// normalizeDeadline converts an RFC 3339 timestamp into the UTC, millisecond precision form the Apple Business API uses.
func normalizeDeadline(value string) (string, error) {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", fmt.Errorf("invalid mdm_migration_deadline %q: %w", value, err)
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z"), nil
}

// sameInstant reports whether Apple's deadline and a configured one name the same instant, whatever their formatting. A null or unparseable configured value never matches.
func sameInstant(apple string, configured types.String) bool {
	if configured.IsNull() || configured.IsUnknown() {
		return false
	}
	a, err := time.Parse(time.RFC3339, apple)
	if err != nil {
		return false
	}
	c, err := time.Parse(time.RFC3339, configured.ValueString())
	if err != nil {
		return false
	}
	return a.Equal(c)
}
