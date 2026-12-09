// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package common_test

import (
	"net/url"
	"testing"

	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

func TestDataSourceID(t *testing.T) {
	args := url.Values{"filter[type]": {"X"}, "limit": {"5"}}

	if a, b := common.DataSourceID("axm_apps", args), common.DataSourceID("axm_apps", url.Values{"limit": {"5"}, "filter[type]": {"X"}}); a != b {
		t.Errorf("the same arguments must give the same id, got %q and %q", a, b)
	}
	if common.DataSourceID("axm_apps", nil) != common.DataSourceID("axm_apps", url.Values{}) {
		t.Error("nil and empty arguments must give the same id")
	}
	if common.DataSourceID("axm_apps", args) == common.DataSourceID("axm_apps", url.Values{"limit": {"6"}, "filter[type]": {"X"}}) {
		t.Error("different arguments must give different ids")
	}
	if common.DataSourceID("axm_apps", nil) == common.DataSourceID("axm_users", nil) {
		t.Error("different data sources must give different ids")
	}
	if len(args) != 2 {
		t.Error("DataSourceID must not modify the arguments it is given")
	}
}
