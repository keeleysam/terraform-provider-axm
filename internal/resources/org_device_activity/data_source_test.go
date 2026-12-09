// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_activity_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_device_activity"
)

const name = "data.axm_org_device_activity.test"

func config(id string) string {
	return fmt.Sprintf(`
data "axm_org_device_activity" "test" {
  id = %q
}
`, id)
}

func TestOrgDeviceActivityDataSourceMetadata(t *testing.T) {
	ds := org_device_activity.NewOrgDeviceActivityDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)
	if resp.TypeName != "axm_org_device_activity" {
		t.Errorf("expected axm_org_device_activity, got %q", resp.TypeName)
	}
}

func TestOrgDeviceActivityDataSourceSchema(t *testing.T) {
	ds := org_device_activity.NewOrgDeviceActivityDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	if !resp.Schema.Attributes["id"].IsRequired() {
		t.Error("expected 'id' to be Required")
	}
	for _, attr := range []string{"status", "sub_status", "created_date_time", "completed_date_time", "download_url"} {
		a, ok := resp.Schema.Attributes[attr]
		if !ok {
			t.Errorf("attribute %q not found", attr)
		} else if !a.IsComputed() {
			t.Errorf("expected attribute %q to be Computed", attr)
		}
	}
	if !resp.Schema.Attributes["download_url"].IsSensitive() {
		t.Error("download_url is a signed blobstore URL and must be Sensitive")
	}
}

func TestOrgDeviceActivityDataSource_completed(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddFinishedActivity("COMPLETED", "COMPLETED_WITH_SUCCESS")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: config(id),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, tfjsonpath.New("id"), knownvalue.StringExact(id)),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("status"), knownvalue.StringExact("COMPLETED")),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("sub_status"), knownvalue.StringExact("COMPLETED_WITH_SUCCESS")),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("created_date_time"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("completed_date_time"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("download_url"), knownvalue.NotNull()),
				statecheck.ExpectSensitiveValue(name, tfjsonpath.New("download_url")),
			},
		}},
	})
}

func TestOrgDeviceActivityDataSource_stopped(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddFinishedActivity("STOPPED", "STOPPING")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: config(id),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, tfjsonpath.New("status"), knownvalue.StringExact("STOPPED")),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("sub_status"), knownvalue.StringExact("STOPPING")),
			},
		}},
	})
}

func TestOrgDeviceActivityDataSource_partialFailure(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddFinishedActivity("FAILED", "COMPLETED_WITH_FAILURE")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: config(id),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, tfjsonpath.New("status"), knownvalue.StringExact("FAILED")),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("sub_status"), knownvalue.StringExact("COMPLETED_WITH_FAILURE")),
			},
		}},
	})
}

func TestOrgDeviceActivityDataSource_unknownID(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      config("no-such-activity"),
			ExpectError: regexp.MustCompile(`(?s)Activity Not Found.*no-such-activity`),
		}},
	})
}
