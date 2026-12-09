// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_devices

import (
	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

// The values Apple documents for each enum filter at https://developer.apple.com/documentation/applebusinessapi/get-org-devices.
var (
	productFamilies     = []string{"Mac", "iPhone", "iPad", "iPod", "AppleTV", "Watch", "Vision"}
	purchaseSourceTypes = []string{"APPLE", "RESELLER", "MANUALLY_ADDED"}
	deviceStatuses      = []string{"ASSIGNED", "UNASSIGNED"}
)

// filterID is a stable identifier for a set of filter values, so the same filters always give the same id.
func filterID(f client.OrgDeviceFilter) string {
	return common.FilterID(f.QueryParams())
}
