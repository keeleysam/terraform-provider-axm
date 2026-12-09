// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_devices_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

const dsName = "data.axm_org_devices.test"

func filterConfig(body string) string {
	return fmt.Sprintf("data \"axm_org_devices\" \"test\" {\n%s\n}\n", body)
}

// fleet seeds four devices: two iPads (one assigned, one from a reseller order), an iPhone and a Mac.
func fleet(t *testing.T) *fakeapple.Server {
	t.Helper()
	s := fakeapple.New(t)
	mdm := s.AddMdmServer("server one")
	s.AddOrgDevice("IPAD1", "iPad")
	s.AddOrgDevice("IPAD2", "iPad")
	s.AddOrgDevice("PHONE1", "iPhone")
	s.AddOrgDevice("MAC1", "Mac")
	s.SetAssigned("IPAD1", mdm)
	s.SetOrgDeviceOrder("IPAD2", fakeapple.OrgDeviceOrder{OrderNumber: "ORD-100", OrderDateTime: "2025-03-01T00:00:00.000Z", PurchaseSourceType: "RESELLER"})
	s.SetOrgDeviceOrder("MAC1", fakeapple.OrgDeviceOrder{OrderNumber: "ORD-200", OrderDateTime: "2025-06-01T00:00:00.000Z", PurchaseSourceType: "APPLE"})
	s.SetOrgDeviceAddedToOrg("IPAD1", "2024-01-10T00:00:00.000Z")
	s.SetOrgDeviceAddedToOrg("IPAD2", "2024-06-10T00:00:00.000Z")
	s.SetOrgDeviceAddedToOrg("PHONE1", "2025-01-10T00:00:00.000Z")
	s.SetOrgDeviceAddedToOrg("MAC1", "2025-07-10T00:00:00.000Z")
	acctest.UseFake(t, s)
	return s
}

func serialsCheck(serials ...string) []statecheck.StateCheck {
	checks := []statecheck.StateCheck{statecheck.ExpectKnownValue(dsName, tfjsonpath.New("devices"), knownvalue.ListSizeExact(len(serials)))}
	for i, serial := range serials {
		checks = append(checks, statecheck.ExpectKnownValue(dsName, tfjsonpath.New("devices").AtSliceIndex(i).AtMapKey("serial_number"), knownvalue.StringExact(serial)))
	}
	return checks
}

func TestOrgDevicesFilters(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		want   []string
		query  string
		absent []string
	}{
		{name: "no filter", body: ``, want: []string{"IPAD1", "IPAD2", "PHONE1", "MAC1"}},
		{name: "serial_number", body: `serial_number = ["PHONE1"]`, want: []string{"PHONE1"}, query: "filter[serialNumber]=PHONE1"},
		{name: "product_family", body: `product_family = ["iPad"]`, want: []string{"IPAD1", "IPAD2"}, query: "filter[productFamily]=iPad"},
		{name: "purchase_source_type", body: `purchase_source_type = ["RESELLER"]`, want: []string{"IPAD2"}, query: "filter[purchaseSourceType]=RESELLER"},
		{name: "order_number", body: `order_number = ["ORD-200"]`, want: []string{"MAC1"}, query: "filter[orderNumber]=ORD-200"},
		{name: "status", body: `status = ["ASSIGNED"]`, want: []string{"IPAD1"}, query: "filter[status]=ASSIGNED"},
		{name: "two serials", body: `serial_number = ["PHONE1", "MAC1"]`, want: []string{"PHONE1", "MAC1"}, query: "filter[serialNumber]=MAC1,PHONE1"},
		{name: "two product families", body: `product_family = ["iPhone", "iPad"]`, want: []string{"IPAD1", "IPAD2", "PHONE1"}, query: "filter[productFamily]=iPad,iPhone"},
		{name: "two statuses", body: `status = ["ASSIGNED", "UNASSIGNED"]`, want: []string{"IPAD1", "IPAD2", "PHONE1", "MAC1"}, query: "filter[status]=ASSIGNED,UNASSIGNED"},
		{name: "two order numbers", body: `order_number = ["ORD-200", "ORD-100"]`, want: []string{"IPAD2", "MAC1"}, query: "filter[orderNumber]=ORD-100,ORD-200"},
		{name: "two purchase source types", body: `purchase_source_type = ["APPLE", "RESELLER"]`, want: []string{"IPAD2", "MAC1"}, query: "filter[purchaseSourceType]=APPLE,RESELLER"},
		{name: "added gt", body: `added_to_org_date_time = { gt = "2024-06-10T00:00:00Z" }`, want: []string{"PHONE1", "MAC1"}, query: "filter[addedToOrgDateTime][GT]=2024-06-10T00:00:00Z"},
		{name: "added gte and lt", body: `added_to_org_date_time = { gte = "2024-06-10T00:00:00Z", lt = "2025-07-10T00:00:00Z" }`, want: []string{"IPAD2", "PHONE1"}, query: "filter[addedToOrgDateTime][GTE]=2024-06-10T00:00:00Z"},
		{name: "added lte", body: `added_to_org_date_time = { lte = "2024-06-10T00:00:00Z" }`, want: []string{"IPAD1", "IPAD2"}, query: "filter[addedToOrgDateTime][LTE]=2024-06-10T00:00:00Z"},
		{name: "order range", body: `order_date_time = { gte = "2025-03-01T00:00:00Z", lte = "2025-05-01T00:00:00Z" }`, want: []string{"IPAD2"}, query: "filter[orderDateTime][LTE]=2025-05-01T00:00:00Z"},
		{name: "combined", body: "product_family = [\"iPad\"]\nstatus = [\"UNASSIGNED\"]", want: []string{"IPAD2"}, query: "filter[status]=UNASSIGNED"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := fleet(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps: []resource.TestStep{{
					Config:            filterConfig(tc.body),
					ConfigStateChecks: serialsCheck(tc.want...),
				}},
			})
			if tc.query == "" {
				return
			}
			found := false
			for _, r := range s.Requests() {
				if r.Path != "/v1/orgDevices" {
					continue
				}
				for key, values := range r.Query {
					for _, v := range values {
						if key+"="+v == tc.query {
							found = true
						}
					}
				}
			}
			if !found {
				t.Errorf("no GET /v1/orgDevices carried %s", tc.query)
			}
		})
	}
}

func TestOrgDevicesFilterValidation(t *testing.T) {
	cases := []struct {
		name string
		body string
		err  string
	}{
		{"product_family casing", `product_family = ["ipad"]`, `product_family`},
		{"one bad family among good", `product_family = ["iPad", "Laptop"]`, `Laptop`},
		{"purchase_source_type", `purchase_source_type = ["STORE"]`, `purchase_source_type`},
		{"status", `status = ["assigned"]`, `status`},
		{"empty product_family set", `product_family = []`, `at least 1`},
		{"empty status set", `status = []`, `at least 1`},
		{"empty serial set", `serial_number = []`, `at least 1`},
		{"empty serial element", `serial_number = [""]`, `at least 1`},
		{"empty order number element", `order_number = [""]`, `at least 1`},
		{"bad date", `added_to_org_date_time = { gt = "yesterday" }`, `RFC 3339`},
		{"empty range", `order_date_time = {}`, `at least one`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fleet(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      filterConfig(tc.body),
					ExpectError: regexp.MustCompile(tc.err),
				}},
			})
		})
	}
}

// TestOrgDevicesFilterEnumsAreDocumented checks every value Apple documents for an enum filter at https://developer.apple.com/documentation/applebusinessapi/get-org-devices is accepted.
func TestOrgDevicesFilterEnumsAreDocumented(t *testing.T) {
	enums := map[string][]string{
		"product_family":       {"Mac", "iPhone", "iPad", "iPod", "AppleTV", "Watch", "Vision"},
		"purchase_source_type": {"APPLE", "RESELLER", "MANUALLY_ADDED"},
		"status":               {"ASSIGNED", "UNASSIGNED"},
	}
	for attr, values := range enums {
		t.Run(attr, func(t *testing.T) {
			fleet(t)
			quoted := make([]string, len(values))
			for i, v := range values {
				quoted[i] = fmt.Sprintf("%q", v)
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps:                    []resource.TestStep{{Config: filterConfig(fmt.Sprintf("%s = [%s]", attr, strings.Join(quoted, ", ")))}},
			})
		})
	}
}

// TestOrgDevicesDeterministicID checks the id depends on the filter values only: the same filters give the same id, different filters give different ids.
func TestOrgDevicesDeterministicID(t *testing.T) {
	fleet(t)
	config := `
data "axm_org_devices" "a" {
  product_family = ["iPad", "iPhone"]
  status         = ["ASSIGNED"]
}
data "axm_org_devices" "b" {
  status         = ["ASSIGNED"]
  product_family = ["iPhone", "iPad"]
}
data "axm_org_devices" "c" {
  product_family = ["iPad"]
}
data "axm_org_devices" "none" {}
`
	var ids = map[string]string{}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: config,
			Check: func(s *terraform.State) error {
				for _, n := range []string{"a", "b", "c", "none"} {
					ids[n] = s.RootModule().Resources["data.axm_org_devices."+n].Primary.Attributes["id"]
				}
				return nil
			},
		}},
	})
	if ids["a"] != ids["b"] {
		t.Errorf("same filters gave different ids: %q vs %q", ids["a"], ids["b"])
	}
	if ids["a"] == ids["c"] || ids["a"] == ids["none"] || ids["c"] == ids["none"] {
		t.Errorf("different filters shared an id: %v", ids)
	}
	if ids["none"] == "" || strings.ContainsAny(ids["none"], " :") {
		t.Errorf("id %q is not a hash", ids["none"])
	}
}
