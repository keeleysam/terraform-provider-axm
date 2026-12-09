// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server

import "time"

// The fake completes an activity on its second poll, so tests poll quickly.
func init() {
	activityPollInterval = 10 * time.Millisecond
}
