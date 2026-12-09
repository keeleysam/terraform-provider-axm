// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package configuration_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	tfresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"howett.net/plist"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/configuration"
)

func TestConfigurationResourceMetadata(t *testing.T) {
	r := configuration.NewConfigurationResource()
	resp := tfresource.MetadataResponse{}
	r.Metadata(context.Background(), tfresource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_configuration" {
		t.Errorf("expected TypeName %q, got %q", "axm_configuration", resp.TypeName)
	}
}

func TestConfigurationResourceSchema(t *testing.T) {
	r := configuration.NewConfigurationResource()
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
		{"type", false, false, true},
		{"configured_for_platforms", false, true, true},
		{"configuration_profile", true, false, false},
		{"filename", false, true, true},
		{"created_date_time", false, false, true},
		{"updated_date_time", false, false, true},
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

	configuredAttr, ok := resp.Schema.Attributes["configured_for_platforms"].(resourceschema.SetAttribute)
	if !ok {
		t.Fatal("configured_for_platforms is not a SetAttribute")
	}
	if configuredAttr.ElementType != types.StringType {
		t.Errorf("expected configured_for_platforms ElementType to be StringType")
	}

	configProfileAttr, ok := resp.Schema.Attributes["configuration_profile"].(resourceschema.StringAttribute)
	if !ok {
		t.Fatal("configuration_profile is not a StringAttribute")
	}
	if configProfileAttr.Sensitive {
		t.Error("expected configuration_profile to not be Sensitive")
	}
}

func TestConfigurationResourceIdentitySchema(t *testing.T) {
	r := configuration.NewConfigurationResource()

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

// accTestProfileXML returns a valid configuration profile plist containing a
// Wi-Fi payload. Apple's API rejects profiles with an empty PayloadContent
// array (validation: PayloadContent must have at least one member).
func accTestProfileXML(displayName, identifier, uuid string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>PayloadContent</key>
	<array>
		<dict>
			<key>AutoJoin</key>
			<true/>
			<key>CaptiveBypass</key>
			<false/>
			<key>DisableAssociationMACRandomization</key>
			<false/>
			<key>EncryptionType</key>
			<string>Any</string>
			<key>HIDDEN_NETWORK</key>
			<false/>
			<key>IsHotspot</key>
			<false/>
			<key>PayloadDescription</key>
			<string>Configures Wi-Fi settings</string>
			<key>PayloadDisplayName</key>
			<string>Wi-Fi</string>
			<key>PayloadIdentifier</key>
			<string>com.apple.wifi.managed.%s</string>
			<key>PayloadType</key>
			<string>com.apple.wifi.managed</string>
			<key>PayloadUUID</key>
			<string>%s</string>
			<key>PayloadVersion</key>
			<integer>1</integer>
			<key>ProxyType</key>
			<string>None</string>
			<key>SSID_STR</key>
			<string>Test Network</string>
		</dict>
	</array>
	<key>PayloadDisplayName</key>
	<string>%s</string>
	<key>PayloadIdentifier</key>
	<string>%s</string>
	<key>PayloadType</key>
	<string>Configuration</string>
	<key>PayloadUUID</key>
	<string>%s</string>
	<key>PayloadVersion</key>
	<integer>1</integer>
</dict>
</plist>`, uuid, uuid, displayName, identifier, uuid)
}

func TestAccConfigurationResource_basic(t *testing.T) {
	acctest.PreCheck(t)
	name := "tf-acc-test-config-basic"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "axm_configuration" "test" {
						name                    = %q
						configured_for_platforms = ["PLATFORM_MACOS"]
						configuration_profile    = <<-EOT
%s
EOT
						filename                = "test-configuration.mobileconfig"
					}
				`, name, accTestProfileXML("Test Config", "com.test.profile", "00000000-0000-0000-0000-000000000000")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("axm_configuration.test", "id"),
					resource.TestCheckResourceAttr("axm_configuration.test", "name", name),
					resource.TestCheckResourceAttrSet("axm_configuration.test", "type"),
					resource.TestCheckResourceAttr("axm_configuration.test", "filename", "test-configuration.mobileconfig"),
				),
			},
			{
				Config: fmt.Sprintf(`
					resource "axm_configuration" "test" {
						name                    = %q
						configured_for_platforms = ["PLATFORM_MACOS"]
						configuration_profile    = <<-EOT
%s
EOT
						filename                = "updated-configuration.mobileconfig"
					}
				`, name+"-updated", accTestProfileXML("Updated Config", "com.test.profile.updated", "00000000-0000-0000-0000-000000000001")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axm_configuration.test", "name", name+"-updated"),
					resource.TestCheckResourceAttr("axm_configuration.test", "filename", "updated-configuration.mobileconfig"),
				),
			},
		},
	})
}

func TestAccConfigurationResource_import(t *testing.T) {
	acctest.PreCheck(t)
	name := "tf-acc-test-config-import"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "axm_configuration" "test" {
						name                    = %q
						configured_for_platforms = ["PLATFORM_MACOS"]
						configuration_profile    = <<-EOT
%s
EOT
						filename                = "import-configuration.mobileconfig"
					}
				`, name, accTestProfileXML("Import Config", "com.test.profile.import", "00000000-0000-0000-0000-000000000002")),
			},
			{
				ResourceName:            "axm_configuration.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts", "configuration_profile", "filename"},
			},
		},
	})
}

const addr = "axm_configuration.test"

// testProfile has its dictionary keys out of order and tab indentation, so a server that sorts keys and re-indents (fakeapple.ReformatConfigurationProfiles) returns different text for the same property list.
const testProfile = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>PayloadVersion</key>
	<integer>1</integer>
	<key>PayloadUUID</key>
	<string>8E4C2D7A-6B1F-4C1B-9E55-2C7D5A0B9F11</string>
	<key>PayloadType</key>
	<string>Configuration</string>
	<key>PayloadIdentifier</key>
	<string>com.example.tf</string>
	<key>PayloadDisplayName</key>
	<string>Terraform test</string>
	<key>PayloadContent</key>
	<array>
		<dict>
			<key>PayloadType</key>
			<string>com.apple.wifi.managed</string>
			<key>PayloadVersion</key>
			<integer>1</integer>
			<key>SSID_STR</key>
			<string>Test Network</string>
			<key>AutoJoin</key>
			<true/>
		</dict>
	</array>
</dict>
</plist>
`

func configurationConfig(name, platforms, profile, filename string) string {
	return fmt.Sprintf(`
resource "axm_configuration" "test" {
  name                     = %q
  configured_for_platforms = %s
  configuration_profile    = %q
  filename                 = %q
}
`, name, platforms, profile, filename)
}

func captureID(name string, id *string) resource.TestCheckFunc {
	return func(st *terraform.State) error {
		rs, ok := st.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not in state", name)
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
			return fmt.Errorf("configuration ID was never captured")
		}
		if !s.Configuration(*id).Deleted {
			return fmt.Errorf("configuration %s was not deleted", *id)
		}
		return nil
	}
}

func TestConfiguration_profileRequired(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "axm_configuration" "test" {
  name     = "no-profile"
  filename = "x.mobileconfig"
}
`,
				ExpectError: regexp.MustCompile(`The argument "configuration_profile" is required`),
			},
			{
				Config:      configurationConfig("bad-filename", `["PLATFORM_MACOS"]`, testProfile, "Settings.plist"),
				ExpectError: regexp.MustCompile(`(?s)Attribute filename must end in \.mobileconfig`),
			},
		},
	})
	if n := s.CountRequests("POST", "/v1/configurations"); n != 0 {
		t.Fatalf("%d create requests were sent for an invalid config", n)
	}
}

// TestConfiguration_filenameOptional checks that filename can be left out: the create does not send one, the name Apple generates is recorded, and later applies neither send it nor show it as drift, even after it is changed outside Terraform.
func TestConfiguration_filenameOptional(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string
	config := func(name string) string {
		return fmt.Sprintf(`
resource "axm_configuration" "test" {
  name                  = %q
  configuration_profile = %q
}
`, name, testProfile)
	}
	sentFilename := func(method, prefix string) error {
		for _, r := range s.Requests() {
			if r.Method == method && strings.HasPrefix(r.Path, prefix) && strings.Contains(r.Body, `"filename"`) {
				return fmt.Errorf("%s %s sent a filename although none is in config: %s", method, r.Path, r.Body)
			}
		}
		return nil
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: config("no-filename"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectUnknownValue(addr, tfjsonpath.New("filename"))},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(addr, &id),
					func(st *terraform.State) error {
						if err := sentFilename("POST", "/v1/configurations"); err != nil {
							return err
						}
						return resource.TestCheckResourceAttr(addr, "filename", id+".mobileconfig")(st)
					},
				),
			},
			{
				Config:   config("no-filename"),
				PlanOnly: true,
			},
			{
				Config: config("no-filename-renamed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
				},
				Check: check(func() error {
					if err := sentFilename("PATCH", "/v1/configurations/"); err != nil {
						return err
					}
					if st := s.Configuration(id); st.Name != "no-filename-renamed" || st.Filename != id+".mobileconfig" {
						return fmt.Errorf("fake name %q, filename %q; want the rename and Apple's generated filename kept", st.Name, st.Filename)
					}
					return nil
				}),
			},
		},
	})
}

func TestConfiguration_createReadBackFailureKeepsState(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	config := configurationConfig("read-back", `["PLATFORM_MACOS"]`, testProfile, "read-back.mobileconfig")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { s.FailNext("GET", "/v1/configurations/", http.StatusForbidden) },
				Config:      config,
				ExpectError: regexp.MustCompile(`reading\s+it\s+back\s+failed`),
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionReplace)},
				},
				Check: check(func() error {
					if n := s.CountRequests("POST", "/v1/configurations"); n != 2 {
						return fmt.Errorf("%d create requests, want 2", n)
					}
					if n := s.CountRequests("DELETE", "/v1/configurations/"); n != 1 {
						return fmt.Errorf("%d delete requests, want 1: the configuration created before the failed read must be in state and replaced, not orphaned", n)
					}
					return nil
				}),
			},
		},
	})
}

func TestConfiguration_clearPlatforms(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: configurationConfig("clear", `["PLATFORM_MACOS", "PLATFORM_IOS"]`, testProfile, "clear.mobileconfig"),
				Check:  captureID(addr, &id),
			},
			{
				Config: configurationConfig("clear", `[]`, testProfile, "clear.mobileconfig"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("id"), knownvalue.NotNull()),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("type"), knownvalue.StringExact("CUSTOM_SETTING")),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("created_date_time"), knownvalue.NotNull()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("configured_for_platforms"), knownvalue.SetSizeExact(0)),
				},
				Check: check(func() error {
					if p := s.Configuration(id).Platforms; len(p) != 0 {
						return fmt.Errorf("platforms at Apple = %v, want none", p)
					}
					var sent bool
					for _, r := range s.Requests() {
						if r.Method == "PATCH" && strings.Contains(r.Body, `"configuredForPlatforms":[]`) {
							sent = true
						}
					}
					if !sent {
						return fmt.Errorf("no PATCH sent an empty configuredForPlatforms array")
					}
					return nil
				}),
			},
		},
	})
}

func TestConfiguration_plistReformatNoDrift(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	s.ReformatConfigurationProfiles()
	var id string
	config := configurationConfig("reformat", `["PLATFORM_MACOS"]`, testProfile, "reformat.mobileconfig")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("configuration_profile"), knownvalue.StringExact(testProfile)),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(addr, &id),
					check(func() error {
						if p := s.Configuration(id).Profile; p == testProfile {
							return fmt.Errorf("the fake stored the profile unchanged, so the test proves nothing")
						}
						return nil
					}),
				),
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				Config: configurationConfig("reformat", `["PLATFORM_MACOS"]`, strings.Replace(testProfile, "Test Network", "Other Network", 1), "reformat.mobileconfig"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
				},
				Check: check(func() error {
					if p := s.Configuration(id).Profile; !strings.Contains(p, "Other Network") {
						return fmt.Errorf("changed profile was not sent:\n%s", p)
					}
					return nil
				}),
			},
		},
	})
}

func TestConfiguration_importByIdentity(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	id := s.AddConfiguration("identity-cfg", []string{"PLATFORM_IOS"}, testProfile, "identity.mobileconfig")
	config := configurationConfig("identity-cfg", `["PLATFORM_IOS"]`, testProfile, "identity.mobileconfig")
	importBlock := fmt.Sprintf("import {\n  to = %s\n  identity = {\n    id = %q\n  }\n}\n", addr, id)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: importBlock + config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionNoop)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{"id": knownvalue.StringExact(id)}),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("id"), knownvalue.StringExact(id)),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("type"), knownvalue.StringExact("CUSTOM_SETTING")),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("configuration_profile"), knownvalue.StringExact(testProfile)),
				},
				Check: check(func() error {
					if n := s.CountRequests("PATCH", "/v1/configurations"); n != 0 {
						return fmt.Errorf("import sent %d PATCH requests", n)
					}
					return nil
				}),
			},
			{
				Config:                  config,
				ResourceName:            addr,
				ImportState:             true,
				ImportStateKind:         resource.ImportCommandWithID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
		},
	})
}

// reformatProfile returns profile the way a server that parses and re-serializes it would store it: same property list, sorted keys and two-space indentation.
func reformatProfile(t *testing.T, profile string) string {
	t.Helper()
	var v any
	if _, err := plist.Unmarshal([]byte(profile), &v); err != nil {
		t.Fatal(err)
	}
	out, err := plist.MarshalIndent(v, plist.XMLFormat, "  ")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) == profile {
		t.Fatal("reformatting left the profile unchanged, so the test proves nothing")
	}
	return string(out)
}

func TestConfiguration_importReformattedNoUpdate(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	stored := reformatProfile(t, testProfile)
	id := s.AddConfiguration("reformatted-cfg", []string{"PLATFORM_MACOS"}, stored, "reformatted.mobileconfig")
	config := configurationConfig("reformatted-cfg", `["PLATFORM_MACOS"]`, testProfile, "reformatted.mobileconfig")
	importBlock := fmt.Sprintf("import {\n  to = %s\n  identity = {\n    id = %q\n  }\n}\n", addr, id)
	changed := strings.Replace(testProfile, "Test Network", "Other Network", 1)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: importBlock + config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionNoop)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{"id": knownvalue.StringExact(id)}),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("configuration_profile"), knownvalue.StringExact(stored)),
				},
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: check(func() error {
					if n := s.CountRequests("PATCH", "/v1/configurations"); n != 0 {
						return fmt.Errorf("an equivalent profile sent %d PATCH requests", n)
					}
					return nil
				}),
			},
			{
				Config: configurationConfig("reformatted-cfg", `["PLATFORM_MACOS"]`, changed, "reformatted.mobileconfig"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(addr, tfjsonpath.New("updated_date_time")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("configuration_profile"), knownvalue.StringExact(changed)),
				},
				Check: check(func() error {
					if n := s.CountRequests("PATCH", "/v1/configurations"); n != 1 {
						return fmt.Errorf("a changed profile sent %d PATCH requests, want 1", n)
					}
					if p := s.Configuration(id).Profile; p != changed {
						return fmt.Errorf("Apple has profile:\n%s", p)
					}
					return nil
				}),
			},
		},
	})
}

func TestConfiguration_timeoutsOnlyChangeNoPatch(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string
	withTimeouts := func(update string) string {
		return fmt.Sprintf(`
resource "axm_configuration" "test" {
  name                     = "timeouts"
  configured_for_platforms = ["PLATFORM_MACOS"]
  configuration_profile    = %q
  filename                 = "timeouts.mobileconfig"
  timeouts = {
    update = %q
  }
}
`, testProfile, update)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: withTimeouts("5m"),
				Check:  captureID(addr, &id),
			},
			{
				Config: withTimeouts("7m"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("updated_date_time"), knownvalue.NotNull()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("timeouts").AtMapKey("update"), knownvalue.StringExact("7m")),
				},
				Check: check(func() error {
					if n := s.CountRequests("PATCH", "/v1/configurations"); n != 0 {
						return fmt.Errorf("a timeouts-only change sent %d PATCH requests", n)
					}
					return nil
				}),
			},
		},
	})
}
