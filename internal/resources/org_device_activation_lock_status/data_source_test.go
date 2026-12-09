// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_activation_lock_status_test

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
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_device_activation_lock_status"
)

const serial1 = "FAKESN000001"

func dataSourceConfigFor(serial string) string {
	return fmt.Sprintf(`
data "axm_org_device_activation_lock_status" "test" {
  id = %q
}
`, serial)
}

func TestOrgDeviceActivationLockStatusDataSourceMetadata(t *testing.T) {
	ds := org_device_activation_lock_status.NewOrgDeviceActivationLockStatusDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_org_device_activation_lock_status" {
		t.Errorf("expected TypeName %q, got %q", "axm_org_device_activation_lock_status", resp.TypeName)
	}
}

func TestOrgDeviceActivationLockStatusDataSourceSchema(t *testing.T) {
	ds := org_device_activation_lock_status.NewOrgDeviceActivationLockStatusDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}
	idAttr, ok := resp.Schema.Attributes["id"]
	if !ok {
		t.Fatal("attribute 'id' not found")
	}
	if !idAttr.IsRequired() {
		t.Error("expected 'id' to be Required")
	}
	for _, name := range []string{"is_locked", "lock_type"} {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Errorf("attribute %q not found", name)
			continue
		}
		if !attr.IsComputed() {
			t.Errorf("expected attribute %q to be Computed", name)
		}
	}
}

func TestOrgDeviceActivationLockStatusDataSource_locked(t *testing.T) {
	s := fakeapple.New(t)
	s.AddOrgDevice(serial1, "iPhone")
	s.SetActivationLock(serial1, true, "USER")
	acctest.UseFake(t, s)

	const name = "data.axm_org_device_activation_lock_status.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: dataSourceConfigFor(serial1),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, tfjsonpath.New("id"), knownvalue.StringExact(serial1)),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("is_locked"), knownvalue.Bool(true)),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("lock_type"), knownvalue.StringExact("USER")),
			},
		}},
	})
}

func TestOrgDeviceActivationLockStatusDataSource_notLocked(t *testing.T) {
	s := fakeapple.New(t)
	s.AddOrgDevice(serial1, "iPhone")
	acctest.UseFake(t, s)

	const name = "data.axm_org_device_activation_lock_status.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: dataSourceConfigFor(serial1),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, tfjsonpath.New("is_locked"), knownvalue.Bool(false)),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("lock_type"), knownvalue.StringExact("NONE")),
			},
		}},
	})
}

// TestOrgDeviceActivationLockStatusDataSource_unknownDevice checks that a missing device is an error naming it, not an empty result.
func TestOrgDeviceActivationLockStatusDataSource_unknownDevice(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      dataSourceConfigFor("NOSUCHSERIAL"),
			ExpectError: regexp.MustCompile(`NOSUCHSERIAL`),
		}},
	})
}
