// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package blueprint_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	tfresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	axmprovider "github.com/neilmartin83/terraform-provider-axm/internal/provider"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/blueprint"
)

func TestBlueprintResourceMetadata(t *testing.T) {
	r := blueprint.NewBlueprintResource()
	resp := tfresource.MetadataResponse{}
	r.Metadata(context.Background(), tfresource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_blueprint" {
		t.Errorf("expected TypeName %q, got %q", "axm_blueprint", resp.TypeName)
	}
}

func TestBlueprintResourceSchema(t *testing.T) {
	r := blueprint.NewBlueprintResource()
	resp := tfresource.SchemaResponse{}
	r.Schema(context.Background(), tfresource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}

	tests := []struct {
		name     string
		required bool
		optional bool
		computed bool
	}{
		{"id", false, false, true},
		{"name", true, false, false},
		{"description", false, true, false},
		{"status", false, false, true},
		{"app_license_deficient", false, false, true},
		{"created_date_time", false, false, true},
		{"updated_date_time", false, false, true},
		{"app_ids", false, true, false},
		{"configuration_ids", false, true, false},
		{"package_ids", false, true, false},
		{"org_device_ids", false, true, false},
		{"user_ids", false, true, false},
		{"user_group_ids", false, true, false},
		{"timeouts", false, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attr, ok := resp.Schema.Attributes[tt.name]
			if !ok {
				t.Fatalf("attribute %q not found in schema", tt.name)
			}
			if attr.IsRequired() != tt.required {
				t.Errorf("expected Required=%v, got %v", tt.required, attr.IsRequired())
			}
			if attr.IsOptional() != tt.optional {
				t.Errorf("expected Optional=%v, got %v", tt.optional, attr.IsOptional())
			}
			if attr.IsComputed() != tt.computed {
				t.Errorf("expected Computed=%v, got %v", tt.computed, attr.IsComputed())
			}
		})
	}

	setAttrs := []string{
		"app_ids",
		"configuration_ids",
		"package_ids",
		"org_device_ids",
		"user_ids",
		"user_group_ids",
	}

	for _, name := range setAttrs {
		attr, ok := resp.Schema.Attributes[name].(resourceschema.SetAttribute)
		if !ok {
			t.Fatalf("attribute %q is not a SetAttribute", name)
		}
		if attr.ElementType != types.StringType {
			t.Errorf("expected %q ElementType to be StringType", name)
		}
	}
}

func TestBlueprintResourceIdentitySchema(t *testing.T) {
	r := blueprint.NewBlueprintResource()

	ri, ok := r.(tfresource.ResourceWithIdentity)
	if !ok {
		t.Fatal("resource does not implement ResourceWithIdentity")
	}

	resp := tfresource.IdentitySchemaResponse{}
	ri.IdentitySchema(context.Background(), tfresource.IdentitySchemaRequest{}, &resp)

	idAttr, ok := resp.IdentitySchema.Attributes["id"]
	if !ok {
		t.Fatal("identity schema missing 'id' attribute")
	}

	idIdentityAttr, ok := idAttr.(identityschema.StringAttribute)
	if !ok {
		t.Fatal("identity 'id' attribute is not a StringAttribute")
	}
	if !idIdentityAttr.RequiredForImport {
		t.Error("expected identity 'id' to have RequiredForImport=true")
	}
}

func TestAccBlueprintResource_basic(t *testing.T) {
	acctest.PreCheck(t)
	name := "tf-acc-test-blueprint-basic"
	appID := os.Getenv("AXM_TEST_APP_ID")
	if appID == "" {
		t.Skip("AXM_TEST_APP_ID must be set for this test")
	}
	deviceID := os.Getenv("AXM_TEST_DEVICE_ID")
	if deviceID == "" {
		t.Skip("AXM_TEST_DEVICE_ID must be set for this test")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "axm_blueprint" "test" {
						name        = %q
						description = "Test blueprint created by Terraform acceptance test"
						app_ids        = [%q]
						org_device_ids = [%q]
					}
				`, name, appID, deviceID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("axm_blueprint.test", "id"),
					resource.TestCheckResourceAttr("axm_blueprint.test", "name", name),
					resource.TestCheckResourceAttr("axm_blueprint.test", "description", "Test blueprint created by Terraform acceptance test"),
					resource.TestCheckResourceAttr("axm_blueprint.test", "app_ids.#", "1"),
					resource.TestCheckResourceAttr("axm_blueprint.test", "org_device_ids.#", "1"),
					resource.TestCheckResourceAttrSet("axm_blueprint.test", "status"),
					resource.TestCheckResourceAttrSet("axm_blueprint.test", "created_date_time"),
					resource.TestCheckResourceAttrSet("axm_blueprint.test", "updated_date_time"),
				),
			},
			{
				Config: fmt.Sprintf(`
					resource "axm_blueprint" "test" {
						name        = %q
						description = "Updated description"
						app_ids        = [%q]
						org_device_ids = [%q]
					}
				`, name+"-updated", appID, deviceID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axm_blueprint.test", "name", name+"-updated"),
					resource.TestCheckResourceAttr("axm_blueprint.test", "description", "Updated description"),
					resource.TestCheckResourceAttr("axm_blueprint.test", "app_ids.#", "1"),
					resource.TestCheckResourceAttr("axm_blueprint.test", "org_device_ids.#", "1"),
				),
			},
		},
	})
}

func TestAccBlueprintResource_import(t *testing.T) {
	acctest.PreCheck(t)
	name := "tf-acc-test-blueprint-import"
	appID := os.Getenv("AXM_TEST_APP_ID")
	if appID == "" {
		t.Skip("AXM_TEST_APP_ID must be set for this test")
	}
	deviceID := os.Getenv("AXM_TEST_DEVICE_ID")
	if deviceID == "" {
		t.Skip("AXM_TEST_DEVICE_ID must be set for this test")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "axm_blueprint" "test" {
						name        = %q
						description = "Blueprint for import test"
						app_ids        = [%q]
						org_device_ids = [%q]
					}
				`, name, appID, deviceID),
			},
			{
				ResourceName:      "axm_blueprint.test",
				ImportState:       true,
				ImportStateVerify: true,
				// Import reads no relationship sets: they are managed only once written in config.
				ImportStateVerifyIgnore: []string{"timeouts", "app_ids", "org_device_ids"},
			},
		},
	})
}

const addr = "axm_blueprint.test"

const (
	testDevice  = "C8RX80M0JC6C"
	testApp     = "6745342698"
	testApp2    = "361309726"
	testUser    = "1234567890"
	testPackage = "pkg-1"
)

func captureID(id *string) resource.TestCheckFunc {
	return func(st *terraform.State) error {
		rs, ok := st.RootModule().Resources[addr]
		if !ok {
			return fmt.Errorf("%s not in state", addr)
		}
		*id = rs.Primary.ID
		return nil
	}
}

func check(f func() error) resource.TestCheckFunc {
	return func(*terraform.State) error { return f() }
}

func checkDeleted(s *fakeapple.Server, id *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if *id == "" {
			return fmt.Errorf("blueprint ID was never captured")
		}
		if !s.Blueprint(*id).Deleted {
			return fmt.Errorf("blueprint %s was not deleted", *id)
		}
		return nil
	}
}

// relationshipBodies returns the bodies of requests with the given method to one relationship endpoint.
func relationshipBodies(s *fakeapple.Server, method, relationship string) []string {
	var out []string
	for _, r := range s.Requests() {
		if r.Method == method && strings.HasPrefix(r.Path, "/v1/blueprints/") && strings.HasSuffix(r.Path, "/relationships/"+relationship) {
			out = append(out, r.Body)
		}
	}
	return out
}

func checkMembers(s *fakeapple.Server, id *string, relationship string, want ...string) resource.TestCheckFunc {
	return check(func() error {
		got := slices.Sorted(slices.Values(s.Blueprint(*id).Relationships[relationship]))
		want = slices.Sorted(slices.Values(want))
		if !slices.Equal(got, want) {
			return fmt.Errorf("%s members = %v, want %v", relationship, got, want)
		}
		return nil
	})
}

func blueprintConfig(name, body string) string {
	return fmt.Sprintf(`
resource "axm_blueprint" "test" {
  name = %q
  %s
}
`, name, body)
}

func TestBlueprint_renameLeavesUnmanagedSets(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string
	devices := fmt.Sprintf("org_device_ids = [%q]\n  package_ids = [%q]", testDevice, testPackage)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: blueprintConfig("tf-bp", devices),
				Check:  captureID(&id),
			},
			{
				PreConfig: func() {
					s.AttachToBlueprint(id, "apps", testApp)
					s.AttachToBlueprint(id, "users", testUser)
				},
				Config: blueprintConfig("tf-bp-renamed", devices),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("app_ids"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("user_ids"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("org_device_ids"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(testDevice)})),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "name", "tf-bp-renamed"),
					check(func() error {
						if got := s.Blueprint(id).Name; got != "tf-bp-renamed" {
							return fmt.Errorf("fake name = %q", got)
						}
						for _, r := range s.Requests() {
							if r.Method == "PATCH" && strings.Contains(r.Body, `"description"`) {
								return fmt.Errorf("description was sent although it did not change: %s", r.Body)
							}
						}
						for _, rel := range []string{"apps", "users"} {
							if n := s.BlueprintRelationshipRequests("", rel); n != 0 {
								return fmt.Errorf("%d requests were sent to /relationships/%s", n, rel)
							}
						}
						return nil
					}),
					checkMembers(s, &id, "apps", testApp),
					checkMembers(s, &id, "users", testUser),
					checkMembers(s, &id, "orgDevices", testDevice),
				),
			},
		},
	})
}

// blueprintPatches returns the bodies of PATCH requests to the blueprint itself.
func blueprintPatches(s *fakeapple.Server, id string) []string {
	var out []string
	for _, r := range s.Requests() {
		if r.Method == "PATCH" && r.Path == "/v1/blueprints/"+id {
			out = append(out, r.Body)
		}
	}
	return out
}

// checkDescriptionPatch checks that exactly one more PATCH was sent since *before, carrying want as the description, and that Apple now stores want.
func checkDescriptionPatch(s *fakeapple.Server, id *string, before *int, want string) resource.TestCheckFunc {
	return check(func() error {
		patches := blueprintPatches(s, *id)[*before:]
		if len(patches) != 1 || !strings.Contains(patches[0], fmt.Sprintf(`"description":%q`, want)) {
			return fmt.Errorf("PATCH bodies = %q, want one with \"description\":%q", patches, want)
		}
		if got := s.Blueprint(*id).Description; got != want {
			return fmt.Errorf("fake description = %q, want %q", got, want)
		}
		return nil
	})
}

func TestBlueprint_description(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string
	var before int
	body := fmt.Sprintf("org_device_ids = [%q]\n  package_ids = [%q]", testDevice, testPackage)
	withDescription := func(d string) string {
		return blueprintConfig("tf-bp-desc", fmt.Sprintf("description = %q\n  %s", d, body))
	}
	countPatches := func() { before = len(blueprintPatches(s, id)) }

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: blueprintConfig("tf-bp-desc", body),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("description"), knownvalue.Null()),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(&id),
					check(func() error {
						for _, r := range s.Requests() {
							if r.Method == "POST" && r.Path == "/v1/blueprints" && strings.Contains(r.Body, `"description"`) {
								return fmt.Errorf("create sent a description although none is in config: %s", r.Body)
							}
						}
						if got := s.Blueprint(id).Description; got != "" {
							return fmt.Errorf("fake description = %q, want empty", got)
						}
						return nil
					}),
				),
			},
			{
				PreConfig: func() {
					s.SetBlueprintDescription(id, "Set in the portal")
					countPatches()
				},
				Config: blueprintConfig("tf-bp-desc", body),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("description"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("description"), knownvalue.Null()),
				},
				Check: checkDescriptionPatch(s, &id, &before, ""),
			},
			{
				PreConfig: countPatches,
				Config:    withDescription("First"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("description"), knownvalue.StringExact("First")),
				},
				Check: checkDescriptionPatch(s, &id, &before, "First"),
			},
			{
				PreConfig: countPatches,
				Config:    withDescription("Second"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("description"), knownvalue.StringExact("Second")),
				},
				Check: checkDescriptionPatch(s, &id, &before, "Second"),
			},
			{
				Config:      withDescription(""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Empty blueprint description.*omit the description\s+attribute`),
			},
			{
				PreConfig: countPatches,
				Config:    blueprintConfig("tf-bp-desc", body),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("description"), knownvalue.Null()),
				},
				Check: checkDescriptionPatch(s, &id, &before, ""),
			},
		},
	})
}

// TestBlueprint_createWithDescription checks that a description in config goes out with the create request itself, is stored by Apple, and plans clean afterwards.
func TestBlueprint_createWithDescription(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string
	config := blueprintConfig("tf-bp-create-desc", fmt.Sprintf("description = %q\n  org_device_ids = [%q]\n  package_ids = [%q]", "Created with one", testDevice, testPackage))

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("description"), knownvalue.StringExact("Created with one")),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(&id),
					check(func() error {
						var posts []string
						for _, r := range s.Requests() {
							if r.Method == "POST" && r.Path == "/v1/blueprints" {
								posts = append(posts, r.Body)
							}
						}
						if len(posts) != 1 || !strings.Contains(posts[0], `"description":"Created with one"`) {
							return fmt.Errorf("create bodies = %q, want one carrying \"description\":\"Created with one\"", posts)
						}
						if patches := blueprintPatches(s, id); len(patches) != 0 {
							return fmt.Errorf("create also sent PATCH requests: %q", patches)
						}
						if got := s.Blueprint(id).Description; got != "Created with one" {
							return fmt.Errorf("fake description = %q, want %q", got, "Created with one")
						}
						return nil
					}),
				),
			},
			{
				Config:   config,
				PlanOnly: true,
			},
		},
	})
}

func TestBlueprint_managedSetIsAuthoritative(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string
	var writes int
	config := func(apps ...string) string {
		return blueprintConfig("tf-bp-apps", fmt.Sprintf("org_device_ids = [%q]\n  app_ids = [%s]", testDevice, quoteAll(apps)))
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: config(testApp, testApp2),
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(&id),
					resource.TestCheckResourceAttr(addr, "app_ids.#", "2"),
				),
			},
			{
				Config: config(testApp),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "app_ids.#", "1"),
					checkMembers(s, &id, "apps", testApp),
					check(func() error {
						deletes := relationshipBodies(s, "DELETE", "apps")
						if len(deletes) != 1 || !strings.Contains(deletes[0], testApp2) || strings.Contains(deletes[0], testApp+`"`) {
							return fmt.Errorf("DELETE /relationships/apps bodies = %q, want one removing only %s", deletes, testApp2)
						}
						if posts := relationshipBodies(s, "POST", "apps"); len(posts) != 0 {
							return fmt.Errorf("unexpected POST /relationships/apps: %q", posts)
						}
						return nil
					}),
				),
			},
			{
				PreConfig: func() { s.AttachToBlueprint(id, "apps", testApp2) },
				Config:    config(testApp),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					checkMembers(s, &id, "apps", testApp),
					check(func() error {
						if n := len(relationshipBodies(s, "DELETE", "apps")); n != 2 {
							return fmt.Errorf("%d DELETE /relationships/apps requests, want 2", n)
						}
						return nil
					}),
				),
			},
			{
				PreConfig: func() {
					s.AttachToBlueprint(id, "apps", testApp2)
					writes = appsWrites(s)
				},
				Config: blueprintConfig("tf-bp-apps", fmt.Sprintf("org_device_ids = [%q]", testDevice)),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("app_ids"), knownvalue.Null()),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					checkMembers(s, &id, "apps", testApp, testApp2),
					check(func() error {
						if n := appsWrites(s); n != writes {
							return fmt.Errorf("%d POST/DELETE requests to /relationships/apps after app_ids left config", n-writes)
						}
						return nil
					}),
				),
			},
		},
	})
}

// appsWrites counts POST and DELETE requests to the apps relationship of any blueprint.
func appsWrites(s *fakeapple.Server) int {
	return s.BlueprintRelationshipRequests("POST", "apps") + s.BlueprintRelationshipRequests("DELETE", "apps")
}

func quoteAll(ids []string) string {
	q := make([]string, len(ids))
	for i, id := range ids {
		q[i] = strconv.Quote(id)
	}
	return strings.Join(q, ", ")
}

func TestBlueprint_createNeedsMember(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	want := regexp.MustCompile(`at\s+least\s+one\s+of\s+org_device_ids,\s+user_ids\s+or\s+user_group_ids`)
	wantContent := regexp.MustCompile(`at\s+least\s+one\s+of\s+app_ids,\s+package_ids\s+or\s+configuration_ids`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      blueprintConfig("tf-bp-empty", fmt.Sprintf("app_ids = [%q]", testApp)),
				PlanOnly:    true,
				ExpectError: want,
			},
			{
				Config:      blueprintConfig("tf-bp-empty", fmt.Sprintf("org_device_ids = []\n  user_ids = []\n  app_ids = [%q]", testApp)),
				PlanOnly:    true,
				ExpectError: want,
			},
			{
				Config:      blueprintConfig("tf-bp-no-content", fmt.Sprintf("org_device_ids = [%q]", testDevice)),
				PlanOnly:    true,
				ExpectError: wantContent,
			},
			{
				Config:      blueprintConfig("tf-bp-no-content", fmt.Sprintf("org_device_ids = [%q]\n  app_ids = []\n  package_ids = []\n  configuration_ids = []", testDevice)),
				PlanOnly:    true,
				ExpectError: wantContent,
			},
			{
				PreConfig: func() {
					if n := s.CountRequests("POST", "/v1/blueprints"); n != 0 {
						t.Fatalf("%d blueprint create requests were sent", n)
					}
				},
				Config:             blueprintConfig("tf-bp-group", fmt.Sprintf("user_group_ids = [\"e0484524-fff2-4132-ad29-fe7c6258ce53\"]\n  configuration_ids = [%q]", "config-1")),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: `
resource "terraform_data" "app" {
  input = "` + testApp + `"
}

resource "axm_blueprint" "test" {
  name           = "tf-bp-unknown"
  org_device_ids = ["` + testDevice + `"]
  app_ids        = [terraform_data.app.output]
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// appsReadsAfterLastWrite counts the GETs of the apps relationship that follow the last write to the blueprint's apps (inline at create or through the relationship endpoint), up to the next GET of the blueprint itself. Reading back after a stale first read takes two.
func appsReadsAfterLastWrite(s *fakeapple.Server, id string) int {
	reqs := s.Requests()
	last := -1
	for i, r := range reqs {
		if (r.Method == "POST" && r.Path == "/v1/blueprints") || ((r.Method == "POST" || r.Method == "DELETE") && r.Path == "/v1/blueprints/"+id+"/relationships/apps") {
			last = i
		}
	}
	if last < 0 {
		return 0
	}
	n := 0
	for _, r := range reqs[last+1:] {
		if r.Method == "GET" && r.Path == "/v1/blueprints/"+id {
			break
		}
		if r.Method == "GET" && r.Path == "/v1/blueprints/"+id+"/relationships/apps" {
			n++
		}
	}
	return n
}

func checkReadBackRetried(s *fakeapple.Server, id *string) resource.TestCheckFunc {
	return check(func() error {
		if n := appsReadsAfterLastWrite(s, *id); n != 2 {
			return fmt.Errorf("apps was read %d times after the write, want 2 (one stale read, one retry)", n)
		}
		return nil
	})
}

func TestBlueprint_readAfterWriteLag(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string
	config := func(apps ...string) string {
		return blueprintConfig("tf-bp-lag", fmt.Sprintf("org_device_ids = [%q]\n  app_ids = [%s]", testDevice, quoteAll(apps)))
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				PreConfig: func() { s.LagNextBlueprintWrite("") },
				Config:    config(testApp),
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(&id),
					resource.TestCheckResourceAttr(addr, "app_ids.#", "1"),
					resource.TestCheckResourceAttr(addr, "org_device_ids.#", "1"),
					checkReadBackRetried(s, &id),
				),
			},
			{
				PreConfig: func() { s.LagNextBlueprintWrite(id) },
				Config:    config(testApp, testApp2),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "app_ids.#", "2"),
					checkMembers(s, &id, "apps", testApp, testApp2),
					checkReadBackRetried(s, &id),
				),
			},
		},
	})
}

func TestBlueprint_importByIdentity(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	id := s.AddBlueprint("identity-bp", map[string][]string{"orgDevices": {testDevice}, "apps": {testApp}})
	importBlock := fmt.Sprintf("import {\n  to = %s\n  identity = {\n    id = %q\n  }\n}\n", addr, id)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: importBlock + blueprintConfig("identity-bp", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionNoop)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{"id": knownvalue.StringExact(id)}),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("id"), knownvalue.StringExact(id)),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("app_ids"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("org_device_ids"), knownvalue.Null()),
				},
			},
			{
				Config: blueprintConfig("identity-bp", fmt.Sprintf("org_device_ids = [%q]", testDevice)),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("org_device_ids"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(testDevice)})),
				},
				Check: check(func() error {
					for _, method := range []string{"POST", "DELETE", "PATCH"} {
						if n := s.CountRequests(method, "/v1/blueprints"); n != 0 {
							return fmt.Errorf("%d %s requests were sent although Apple already matches the config", n, method)
						}
					}
					if n := s.BlueprintRelationshipRequests("", "apps"); n != 0 {
						return fmt.Errorf("%d requests were sent to the unmanaged apps relationship", n)
					}
					return nil
				}),
			},
			{
				Config:                  blueprintConfig("identity-bp", fmt.Sprintf("org_device_ids = [%q]", testDevice)),
				ResourceName:            addr,
				ImportState:             true,
				ImportStateKind:         resource.ImportCommandWithID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"org_device_ids", "timeouts"},
			},
		},
	})
}

func TestBlueprint_upgradeStateFrom1x(t *testing.T) {
	ctx := context.Background()
	raw := `{"id":"bp-1","name":"Legacy","description":null,"status":"ACTIVE","app_license_deficient":false,"created_date_time":"2025-01-01T00:00:00Z","updated_date_time":"2026-01-01T00:00:00Z","app_ids":["6745342698"],"configuration_ids":[],"package_ids":null,"device_ids":["C8RX80M0JC6C","FFNX66MNJC6C"],"user_ids":[],"user_group_ids":["g1"],"timeouts":null}`

	srv, err := acctest.ProviderFactories["axm"]()
	if err != nil {
		t.Fatal(err)
	}
	schemaResp, err := srv.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	target, ok := schemaResp.ResourceSchemas["axm_blueprint"]
	if !ok {
		t.Fatal("axm_blueprint is not registered")
	}
	if target.Version != 1 {
		t.Fatalf("schema version = %d, want 1", target.Version)
	}
	resp, err := srv.UpgradeResourceState(ctx, &tfprotov6.UpgradeResourceStateRequest{
		TypeName: "axm_blueprint",
		Version:  0,
		RawState: &tfprotov6.RawState{JSON: []byte(raw)},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("UpgradeResourceState: %s: %s", d.Summary, d.Detail)
		}
	}
	if resp.UpgradedState == nil {
		t.Fatal("no upgraded state")
	}
	val, err := resp.UpgradedState.Unmarshal(target.ValueType())
	if err != nil {
		t.Fatal(err)
	}
	var attrs map[string]tftypes.Value
	if err := val.As(&attrs); err != nil {
		t.Fatal(err)
	}
	set := func(ids ...string) tftypes.Value {
		vals := make([]tftypes.Value, len(ids))
		for i, id := range ids {
			vals[i] = tftypes.NewValue(tftypes.String, id)
		}
		return tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, vals)
	}
	null := tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, nil)
	want := map[string]tftypes.Value{
		"id":                tftypes.NewValue(tftypes.String, "bp-1"),
		"name":              tftypes.NewValue(tftypes.String, "Legacy"),
		"app_ids":           set("6745342698"),
		"configuration_ids": null,
		"package_ids":       null,
		"org_device_ids":    set("C8RX80M0JC6C", "FFNX66MNJC6C"),
		"user_ids":          null,
		"user_group_ids":    set("g1"),
	}
	for k, w := range want {
		if !attrs[k].Equal(w) {
			t.Errorf("%s = %v, want %v", k, attrs[k], w)
		}
	}
	if _, ok := attrs["device_ids"]; ok {
		t.Error("device_ids is still in the upgraded state")
	}
}

// v1xProvider is the real provider with axm_blueprint swapped for the 1.x-shaped shim, so a test step can write schema version 0 state.
type v1xProvider struct {
	provider.Provider
}

func (p v1xProvider) Resources(ctx context.Context) []func() tfresource.Resource {
	var out []func() tfresource.Resource
	for _, f := range p.Provider.Resources(ctx) {
		resp := tfresource.MetadataResponse{}
		f().Metadata(ctx, tfresource.MetadataRequest{ProviderTypeName: "axm"}, &resp)
		if resp.TypeName == "axm_blueprint" {
			out = append(out, blueprint.NewBlueprintResourceV0)
			continue
		}
		out = append(out, f)
	}
	return out
}

var v1xProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"axm": func() (tfprotov6.ProviderServer, error) {
		return providerserver.NewProtocol6WithError(v1xProvider{axmprovider.New("test")()})()
	},
}

func TestBlueprint_upgradeThenOmitSetDoesNotClear(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	id := s.AddBlueprint("legacy-bp", map[string][]string{"orgDevices": {testDevice}, "apps": {testApp, testApp2}})

	resource.UnitTest(t, resource.TestCase{
		CheckDestroy: checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: v1xProviderFactories,
				Config: fmt.Sprintf(`
import {
  to = %s
  id = %q
}

resource "axm_blueprint" "test" {
  name       = "legacy-bp"
  device_ids = [%q]
}
`, addr, id, testDevice),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("app_ids"), knownvalue.SetSizeExact(2)),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("device_ids"), knownvalue.SetSizeExact(1)),
				},
			},
			{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Config:                   blueprintConfig("legacy-bp-renamed", fmt.Sprintf("org_device_ids = [%q]", testDevice)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("app_ids"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("org_device_ids"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(testDevice)})),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "name", "legacy-bp-renamed"),
					checkMembers(s, &id, "apps", testApp, testApp2),
					checkMembers(s, &id, "orgDevices", testDevice),
					check(func() error {
						if n := appsWrites(s); n != 0 {
							return fmt.Errorf("%d POST/DELETE requests were sent to /relationships/apps", n)
						}
						return nil
					}),
				),
			},
		},
	})
}
