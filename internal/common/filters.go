// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package common

import (
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// NormalizedFilterString returns a trimmed string and whether it should be used as a filter.
func NormalizedFilterString(value types.String) (string, bool) {
	if value.IsNull() || value.IsUnknown() {
		return "", false
	}

	trimmed := strings.TrimSpace(value.ValueString())
	if trimmed == "" {
		return "", false
	}

	return trimmed, true
}

// DataSourceID is the id of a data source read: a stable hash of the data source's type name and its arguments, given as the query parameters it sends. The same arguments always give the same id, so a read does not show as a change in a plan, and different data sources or arguments give different ones.
func DataSourceID(typeName string, args url.Values) string {
	params := url.Values{"data_source": {typeName}}
	for key, values := range args {
		params[key] = values
	}
	return FilterID(params)
}
