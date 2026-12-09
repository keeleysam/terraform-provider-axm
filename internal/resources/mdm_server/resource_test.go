// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	tfresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_server"
)

const addr = "axm_mdm_server.test"

const unknownRotationWarning = "server_certificate_wo_version is unknown until apply; if it changes, a new certificate is sent, which immediately invalidates this server's current ADE token. Download a new token from Apple Business and upload it to your MDM afterwards."

const rotationWarning = "Changing server_certificate_wo_version sends a new certificate, which immediately invalidates this server's current ADE token. Download a new token from Apple Business and upload it to your MDM afterwards."

const adoptionWarning = "server_certificate_wo_version recorded without sending a certificate; bump it to rotate."

type testCert struct {
	pem string
	der []byte
	sha string
}

// newTestCert makes a self-signed certificate. P-256 keeps it fast; Apple's servers use RSA, which the provider treats the same way.
func newTestCert(t *testing.T, cn string) testCert {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(30 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	return testCert{
		pem: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		der: der,
		sha: hex.EncodeToString(sum[:]),
	}
}

func b64(s []byte) string { return base64.StdEncoding.EncodeToString(s) }

// pemHeredoc renders PEM text as an HCL heredoc whose value is exactly the PEM, trailing newline included.
func pemHeredoc(p string) string {
	return "<<EOT\n" + p + "EOT\n"
}

// serverConfig renders an axm_mdm_server.test block with a PEM certificate. extra is inserted verbatim.
func serverConfig(name string, cert testCert, version int, extra string) string {
	return fmt.Sprintf(`
resource "axm_mdm_server" "test" {
  server_name                   = %q
  server_certificate_name       = "%s.pem"
  server_certificate_wo_version = %d
  server_certificate_wo         = %s
  %s
}
`, name, name, version, pemHeredoc(cert.pem), extra)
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

// patchBodiesContaining returns the bodies of PATCH requests to MDM servers that contain needle.
func patchBodiesContaining(s *fakeapple.Server, needle string) []string {
	var out []string
	for _, r := range s.Requests() {
		if r.Method == "PATCH" && strings.HasPrefix(r.Path, "/v1/mdmServers/") && strings.Contains(r.Body, needle) {
			out = append(out, r.Body)
		}
	}
	return out
}

func checkDeleted(s *fakeapple.Server, id *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if *id == "" {
			return fmt.Errorf("server ID was never captured")
		}
		if !s.MdmServer(*id).Deleted {
			return fmt.Errorf("server %s was not deleted", *id)
		}
		return nil
	}
}

func TestMdmServer_basic(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	cert := newTestCert(t, "tf-basic")
	var id string

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: serverConfig("tf-basic", cert, 1, "enable_mdm_disown_flag = false"),
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(addr, &id),
					resource.TestCheckResourceAttr(addr, "server_name", "tf-basic"),
					resource.TestCheckResourceAttr(addr, "enable_mdm_disown_flag", "false"),
					resource.TestCheckResourceAttr(addr, "server_type", "MDM"),
					resource.TestCheckResourceAttr(addr, "status", "ACTIVE"),
					resource.TestCheckResourceAttr(addr, "default_product_families.#", "0"),
					resource.TestCheckResourceAttr(addr, "server_certificate_name", "tf-basic.pem"),
					resource.TestCheckResourceAttr(addr, "server_certificate_wo_version", "1"),
					resource.TestCheckResourceAttr(addr, "server_certificate_sha256", cert.sha),
					resource.TestCheckNoResourceAttr(addr, "server_certificate_wo"),
					resource.TestCheckResourceAttrSet(addr, "created_date_time"),
					resource.TestCheckResourceAttrSet(addr, "updated_date_time"),
					check(func() error {
						st := s.MdmServer(id)
						switch {
						case st.Name != "tf-basic":
							return fmt.Errorf("fake name = %q", st.Name)
						case st.DisownFlag:
							return fmt.Errorf("fake disown flag = true, want false")
						case st.CertificatePatches != 0:
							return fmt.Errorf("CertificatePatches = %d after create, want 0", st.CertificatePatches)
						case st.CertificateName != "tf-basic.pem":
							return fmt.Errorf("certificate name = %q", st.CertificateName)
						case st.CertificateData != b64([]byte(cert.pem)):
							return fmt.Errorf("certificate data is not base64 of the PEM")
						}
						return nil
					}),
				),
			},
			{
				Config: serverConfig("tf-basic-renamed", cert, 1, "enable_mdm_disown_flag = false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "server_name", "tf-basic-renamed"),
					check(func() error {
						st := s.MdmServer(id)
						if st.Name != "tf-basic-renamed" {
							return fmt.Errorf("fake name = %q", st.Name)
						}
						if st.CertificatePatches != 0 {
							return fmt.Errorf("CertificatePatches = %d after rename, want 0", st.CertificatePatches)
						}
						return nil
					}),
				),
			},
		},
	})
}

// TestMdmServer_disownFlagDefault checks that an omitted enable_mdm_disown_flag means Apple's default, true: it is planned and sent at create, and a false set outside Terraform shows as drift that the next apply puts back to true.
func TestMdmServer_disownFlagDefault(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	cert := newTestCert(t, "tf-disown")
	var id string
	config := serverConfig("tf-disown", cert, 1, "")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("enable_mdm_disown_flag"), knownvalue.Bool(true)),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(addr, &id),
					resource.TestCheckResourceAttr(addr, "enable_mdm_disown_flag", "true"),
					check(func() error {
						var posts []string
						for _, r := range s.Requests() {
							if r.Method == "POST" && r.Path == "/v1/mdmServers" {
								posts = append(posts, r.Body)
							}
						}
						if len(posts) != 1 || !strings.Contains(posts[0], `"enableMdmDisownFlag":true`) {
							return fmt.Errorf("create bodies = %q, want one sending enableMdmDisownFlag true", posts)
						}
						if !s.MdmServer(id).DisownFlag {
							return fmt.Errorf("fake disown flag = false, want true")
						}
						return nil
					}),
				),
			},
			{
				PreConfig: func() { s.SetMdmServerDisownFlag(id, false) },
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("enable_mdm_disown_flag"), knownvalue.Bool(true)),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "enable_mdm_disown_flag", "true"),
					check(func() error {
						if bodies := patchBodiesContaining(s, `"enableMdmDisownFlag":true`); len(bodies) != 1 {
							return fmt.Errorf("PATCH bodies setting the disown flag back = %q, want one", bodies)
						}
						if !s.MdmServer(id).DisownFlag {
							return fmt.Errorf("fake disown flag = false after apply, want true")
						}
						if n := s.MdmServer(id).CertificatePatches; n != 0 {
							return fmt.Errorf("CertificatePatches = %d, want 0", n)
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

func TestMdmServer_certificateRotation(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	cert1 := newTestCert(t, "rotate-1")
	cert2 := newTestCert(t, "rotate-2")
	var id string

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: serverConfig("tf-rotate", cert1, 1, ""),
				Check:  captureID(addr, &id),
			},
			{
				Config:             serverConfig("tf-rotate", cert2, 2, ""),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: serverConfig("tf-rotate", cert2, 2, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("server_certificate_sha256"), knownvalue.StringExact(cert2.sha)),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "server_certificate_wo_version", "2"),
					resource.TestCheckResourceAttr(addr, "server_certificate_sha256", cert2.sha),
					check(func() error {
						st := s.MdmServer(id)
						if st.CertificatePatches != 1 {
							return fmt.Errorf("CertificatePatches = %d, want 1", st.CertificatePatches)
						}
						if st.CertificateData != b64([]byte(cert2.pem)) {
							return fmt.Errorf("the new certificate was not sent")
						}
						return nil
					}),
				),
			},
			{
				Config:   serverConfig("tf-rotate", cert2, 2, ""),
				PlanOnly: true,
			},
		},
	})

	diags := modifyPlan(t, s, cert2.pem, new(int64(1)), new(int64(2)))
	if !hasWarning(diags, rotationWarning) {
		t.Fatalf("plan diagnostics for a version change %v do not contain the rotation warning", diags)
	}
	if diags := modifyPlan(t, s, cert2.pem, nil, new(int64(1))); hasWarning(diags, rotationWarning) || !hasWarning(diags, adoptionWarning) || diags.HasError() {
		t.Fatalf("adopting a certificate (no prior version) must warn that nothing is sent, not about rotation, and not fail, got %v", diags)
	}
	if diags := modifyPlan(t, s, cert2.pem, new(int64(2)), new(int64(2))); len(diags) != 0 {
		t.Fatalf("an unchanged version must not produce diagnostics, got %v", diags)
	}
	unknown := tftypes.NewValue(tftypes.Number, tftypes.UnknownValue)
	if diags := modifyPlanValue(t, s, cert2.pem, new(int64(2)), unknown); !hasWarning(diags, unknownRotationWarning) || diags.HasError() {
		t.Fatalf("a version unknown at plan time for a server with a recorded version must warn, got %v", diags)
	}
	if diags := modifyPlanValue(t, s, cert2.pem, nil, unknown); len(diags) != 0 {
		t.Fatalf("a version unknown at plan time with none recorded (adoption) must not warn, got %v", diags)
	}
}

/*
TestMdmServer_movedFrom1x covers adopting a server whose certificate the provider has never recorded, the situation after a moved block from axm_device_management_service (MoveState leaves server_certificate_wo_version null, see TestMdmServer_moveStateFrom1x) or an import. The config carries the certificate and version 1: the first apply must record the version without sending the certificate, because any certificate PATCH resets the server's ADE token. A later version bump does send it.
*/
func TestMdmServer_movedFrom1x(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	cert := newTestCert(t, "legacy")
	cert2 := newTestCert(t, "legacy-2")
	id := s.AddMdmServer("legacy-server")
	importBlock := fmt.Sprintf("import {\n  to = %s\n  id = %q\n}\n", addr, id)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: importBlock + serverConfig("legacy-server", cert, 1, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("server_certificate_sha256"), knownvalue.StringExact(cert.sha)),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "id", id),
					resource.TestCheckResourceAttr(addr, "server_certificate_wo_version", "1"),
					resource.TestCheckResourceAttr(addr, "server_certificate_sha256", cert.sha),
					check(func() error {
						if n := s.MdmServer(id).CertificatePatches; n != 0 {
							return fmt.Errorf("CertificatePatches = %d after adoption, want 0", n)
						}
						if bodies := patchBodiesContaining(s, "serverCertificate"); len(bodies) != 0 {
							return fmt.Errorf("adoption sent the certificate: %q", bodies)
						}
						return nil
					}),
				),
			},
			{
				Config: serverConfig("legacy-server", cert2, 2, ""),
				Check: check(func() error {
					if n := s.MdmServer(id).CertificatePatches; n != 1 {
						return fmt.Errorf("CertificatePatches = %d after bumping the version, want 1", n)
					}
					return nil
				}),
			},
		},
	})
}

func TestMdmServer_renameDoesNotTouchDevices(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	cert := newTestCert(t, "devices")
	const serial = "F4GX2FTFJC6F"
	var id string

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: serverConfig("tf-devices", cert, 1, ""),
				Check:  captureID(addr, &id),
			},
			{
				PreConfig: func() {
					s.AddOrgDevice(serial, "IPHONE")
					s.SetAssigned(serial, id)
				},
				Config: serverConfig("tf-devices-renamed", cert, 1, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "server_name", "tf-devices-renamed"),
					check(func() error {
						if n := s.CountRequests("POST", "/v1/orgDeviceActivities"); n != 0 {
							return fmt.Errorf("%d device activities were started", n)
						}
						if got := s.Assigned(serial); got != id {
							return fmt.Errorf("device assigned to %q after rename, want %q", got, id)
						}
						return nil
					}),
				),
			},
			{
				PreConfig: func() { s.SetAssigned(serial, "") },
				Config:    serverConfig("tf-devices-renamed", cert, 1, ""),
			},
		},
	})
}

func TestMdmServer_familiesUnmanaged(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	id := s.AddMdmServer("portal-server", "APPLE_TV")
	config := fmt.Sprintf(`
import {
  to = %s
  id = %q
}

resource "axm_mdm_server" "test" {
  server_name = "portal-server-renamed"
}
`, addr, id)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "server_name", "portal-server-renamed"),
					resource.TestCheckTypeSetElemAttr(addr, "default_product_families.*", "APPLE_TV"),
					check(func() error {
						st := s.MdmServer(id)
						if st.Name != "portal-server-renamed" {
							return fmt.Errorf("fake name = %q", st.Name)
						}
						if !slices.Equal(st.Families, []string{"APPLE_TV"}) {
							return fmt.Errorf("families = %v, want [APPLE_TV]", st.Families)
						}
						if bodies := patchBodiesContaining(s, "defaultProductFamilies"); len(bodies) != 0 {
							return fmt.Errorf("unmanaged families were sent: %q", bodies)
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

func TestMdmServer_familiesConflict(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	cert := newTestCert(t, "conflict")
	holder := s.AddMdmServer("holder-server", "IPAD")
	var id string
	config := serverConfig("tf-conflict", cert, 1, `default_product_families = ["IPAD"]`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy: func(st *terraform.State) error {
			if err := checkDeleted(s, &id)(st); err != nil {
				return err
			}
			if h := s.MdmServer(holder); h.Deleted || !slices.Equal(h.Families, []string{"IPAD"}) {
				return fmt.Errorf("holder server changed: %+v", h)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				// The families PATCH after the create gets Apple's 409; apply still succeeds (with a warning), so the new server is not tainted.
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(addr, &id),
					check(func() error {
						if st := s.MdmServer(id); st.Deleted || len(st.Families) != 0 {
							return fmt.Errorf("created server = %+v, want it kept with no families", st)
						}
						return nil
					}),
				),
				ExpectNonEmptyPlan: true,
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
				},
				ExpectError: regexp.MustCompile(`Device type IPAD is already the default on MDM server\s+holder-server\s+\(` + holder + `\)\.\s+Remove it from that\s+server's\s+default_product_families\s+first,\s+then\s+apply\s+again\.`),
			},
		},
	})
}

func TestMdmServer_destroyRefusedWithDevices(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	cert := newTestCert(t, "refuse")
	const serial = "FFNX66MNJC6C"
	var id string
	config := serverConfig("tf-refuse", cert, 1, "")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  captureID(addr, &id),
			},
			{
				PreConfig: func() {
					s.AddOrgDevice(serial, "IPHONE")
					s.SetAssigned(serial, id)
				},
				Config:      config,
				Destroy:     true,
				ExpectError: regexp.MustCompile(`has 1 devices assigned`),
			},
			{
				PreConfig: func() {
					if s.MdmServer(id).Deleted {
						t.Fatalf("server was deleted although a device was assigned")
					}
					if got := s.Assigned(serial); got != id {
						t.Fatalf("device assignment changed to %q", got)
					}
					if n := s.CountRequests("POST", "/v1/orgDeviceActivities"); n != 0 {
						t.Fatalf("%d device activities were started", n)
					}
					s.SetAssigned(serial, "")
				},
				Config: config,
			},
		},
	})
}

func TestMdmServer_destroyClearsOwnFamilies(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	cert := newTestCert(t, "families")
	var id string

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			checkDeleted(s, &id),
			check(func() error {
				if f := s.MdmServer(id).Families; len(f) != 0 {
					return fmt.Errorf("families = %v after destroy, want none", f)
				}
				return nil
			}),
		),
		Steps: []resource.TestStep{
			{
				Config: serverConfig("tf-families", cert, 1, `default_product_families = ["MAC"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(addr, &id),
					resource.TestCheckTypeSetElemAttr(addr, "default_product_families.*", "MAC"),
					check(func() error {
						if f := s.MdmServer(id).Families; !slices.Equal(f, []string{"MAC"}) {
							return fmt.Errorf("families = %v, want [MAC]", f)
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestMdmServer_importByIdentity(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	id := s.AddMdmServer("identity-server", "WATCH")
	config := `
resource "axm_mdm_server" "test" {
  server_name = "identity-server"
}
`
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
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("server_certificate_wo_version"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("server_certificate_sha256"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("server_certificate_name"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("default_product_families"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("WATCH")})),
				},
				Check: check(func() error {
					if n := s.CountRequests("PATCH", "/v1/mdmServers"); n != 0 {
						return fmt.Errorf("import sent %d PATCH requests", n)
					}
					return nil
				}),
			},
			{
				Config:            config,
				ResourceName:      addr,
				ImportState:       true,
				ImportStateKind:   resource.ImportCommandWithID,
				ImportStateVerify: true,
			},
		},
	})
}

func TestMdmServer_certificateInputForms(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	cert := newTestCert(t, "forms")
	cert2 := newTestCert(t, "forms-2")
	ids := map[string]*string{"pem": new(string), "b64pem": new(string), "b64der": new(string)}

	config := func(pemCert testCert, pemVersion int) string {
		return fmt.Sprintf(`
resource "axm_mdm_server" "pem" {
  server_name                   = "tf-pem"
  server_certificate_name       = "pem.pem"
  server_certificate_wo_version = %d
  server_certificate_wo         = %s
}

resource "axm_mdm_server" "b64pem" {
  server_name                   = "tf-b64pem"
  server_certificate_name       = "b64pem.pem"
  server_certificate_wo_version = 1
  server_certificate_wo         = %q
}

resource "axm_mdm_server" "b64der" {
  server_name                   = "tf-b64der"
  server_certificate_name       = "b64der.cer"
  server_certificate_wo_version = 1
  server_certificate_wo         = %q
}
`, pemVersion, pemHeredoc(pemCert.pem), b64([]byte(cert.pem)), b64(cert.der))
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(cert, 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID("axm_mdm_server.pem", ids["pem"]),
					captureID("axm_mdm_server.b64pem", ids["b64pem"]),
					captureID("axm_mdm_server.b64der", ids["b64der"]),
					resource.TestCheckResourceAttr("axm_mdm_server.pem", "server_certificate_sha256", cert.sha),
					resource.TestCheckResourceAttr("axm_mdm_server.b64pem", "server_certificate_sha256", cert.sha),
					resource.TestCheckResourceAttr("axm_mdm_server.b64der", "server_certificate_sha256", cert.sha),
					check(func() error {
						pemData := s.MdmServer(*ids["pem"]).CertificateData
						if pemData != b64([]byte(cert.pem)) {
							return fmt.Errorf("PEM input sent %q, want base64 of the PEM", pemData)
						}
						if got := s.MdmServer(*ids["b64pem"]).CertificateData; got != pemData {
							return fmt.Errorf("base64-of-PEM input sent %q, PEM input sent %q", got, pemData)
						}
						if got := s.MdmServer(*ids["b64der"]).CertificateData; got != b64(cert.der) {
							return fmt.Errorf("base64-of-DER input sent %q, want base64 of the DER", got)
						}
						return nil
					}),
				),
			},
			{
				Config: config(cert2, 2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue("axm_mdm_server.pem", tfjsonpath.New("server_certificate_sha256"), knownvalue.StringExact(cert2.sha)),
						plancheck.ExpectResourceAction("axm_mdm_server.b64pem", plancheck.ResourceActionNoop),
						plancheck.ExpectResourceAction("axm_mdm_server.b64der", plancheck.ResourceActionNoop),
					},
				},
				Check: resource.TestCheckResourceAttr("axm_mdm_server.pem", "server_certificate_sha256", cert2.sha),
			},
		},
	})
}

func TestMdmServer_invalidCertificate(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "axm_mdm_server" "test" {
  server_name                   = "tf-invalid"
  server_certificate_name       = "bad.pem"
  server_certificate_wo_version = 1
  server_certificate_wo         = "not a certificate"
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid server certificate`),
			},
			{
				Config: `
resource "axm_mdm_server" "test" {
  server_name = "tf-no-certificate"
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`server_certificate_wo is required`),
			},
		},
	})
	if n := s.CountRequests("POST", "/v1/mdmServers"); n != 0 {
		t.Fatalf("%d servers were created from an invalid config", n)
	}
}

func TestMdmServer_schoolScopeRefused(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	t.Setenv("AXM_SCOPE", "school.api")
	cert := newTestCert(t, "school")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      serverConfig("tf-school", cert, 1, ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`business\.api`),
			},
		},
	})
}

// TestMdmServer_moveStateFrom1x feeds raw axm_device_management_service state, as 1.x providers wrote it, through the provider's MoveResourceState.
func TestMdmServer_moveStateFrom1x(t *testing.T) {
	ctx := context.Background()
	cases := map[string]struct {
		raw  string
		want map[string]tftypes.Value
	}{
		"v1.9": {
			raw: `{"id":"ABC123","name":"Legacy MDM","type":"MDM","status":"ACTIVE","device_count":2,"default_product_families":["MAC","IPAD"],"last_connected_date_time":"2026-01-02T03:04:05Z","last_connected_ip":"192.0.2.1","created_date_time":"2025-01-01T00:00:00Z","updated_date_time":"2026-01-01T00:00:00Z","allow_release":false,"server_certificate":{"name":"PublicKey.pem","data":"LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0t"},"timeouts":null,"device_ids":["F4GX2FTFJC6F","FFNX66MNJC6C"],"migrated_devices":[{"id":"F4GX2FTFJC6F","migration_deadline":"2026-03-01T00:00:00Z"}]}`,
			want: map[string]tftypes.Value{
				"id":                            tftypes.NewValue(tftypes.String, "ABC123"),
				"server_name":                   tftypes.NewValue(tftypes.String, "Legacy MDM"),
				"enable_mdm_disown_flag":        tftypes.NewValue(tftypes.Bool, false),
				"server_certificate_name":       tftypes.NewValue(tftypes.String, "PublicKey.pem"),
				"server_certificate_wo_version": tftypes.NewValue(tftypes.Number, nil),
				"server_certificate_sha256":     tftypes.NewValue(tftypes.String, nil),
				"server_certificate_wo":         tftypes.NewValue(tftypes.String, nil),
				"server_type":                   tftypes.NewValue(tftypes.String, "MDM"),
				"status":                        tftypes.NewValue(tftypes.String, "ACTIVE"),
				"created_date_time":             tftypes.NewValue(tftypes.String, "2025-01-01T00:00:00Z"),
				"updated_date_time":             tftypes.NewValue(tftypes.String, "2026-01-01T00:00:00Z"),
				"last_connected_date_time":      tftypes.NewValue(tftypes.String, "2026-01-02T03:04:05Z"),
				"last_connected_ip":             tftypes.NewValue(tftypes.String, "192.0.2.1"),
				"default_product_families": tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, []tftypes.Value{
					tftypes.NewValue(tftypes.String, "IPAD"),
					tftypes.NewValue(tftypes.String, "MAC"),
				}),
			},
		},
		"v1.7 without later attributes": {
			raw: `{"id":"DEF456","name":"Older MDM","type":"MDM","allow_release":true,"server_certificate":null,"device_ids":[],"removed_attribute":"x"}`,
			want: map[string]tftypes.Value{
				"id":                            tftypes.NewValue(tftypes.String, "DEF456"),
				"server_name":                   tftypes.NewValue(tftypes.String, "Older MDM"),
				"enable_mdm_disown_flag":        tftypes.NewValue(tftypes.Bool, true),
				"server_certificate_name":       tftypes.NewValue(tftypes.String, nil),
				"server_certificate_wo_version": tftypes.NewValue(tftypes.Number, nil),
				"server_type":                   tftypes.NewValue(tftypes.String, "MDM"),
				"status":                        tftypes.NewValue(tftypes.String, nil),
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv, err := acctest.ProviderFactories["axm"]()
			if err != nil {
				t.Fatal(err)
			}
			schemaResp, err := srv.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
			if err != nil {
				t.Fatal(err)
			}
			target, ok := schemaResp.ResourceSchemas["axm_mdm_server"]
			if !ok {
				t.Fatal("axm_mdm_server is not registered")
			}
			resp, err := srv.MoveResourceState(ctx, &tfprotov6.MoveResourceStateRequest{
				SourceProviderAddress: "registry.terraform.io/neilmartin83/axm",
				SourceTypeName:        "axm_device_management_service",
				SourceSchemaVersion:   0,
				SourceState:           &tfprotov6.RawState{JSON: []byte(tc.raw)},
				TargetTypeName:        "axm_mdm_server",
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range resp.Diagnostics {
				if d.Severity == tfprotov6.DiagnosticSeverityError {
					t.Fatalf("MoveResourceState: %s: %s", d.Summary, d.Detail)
				}
			}
			if resp.TargetState == nil {
				t.Fatal("no target state")
			}
			val, err := resp.TargetState.Unmarshal(target.ValueType())
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]tftypes.Value
			if err := val.As(&got); err != nil {
				t.Fatal(err)
			}
			for _, removed := range []string{"name", "allow_release", "device_ids", "migrated_devices", "device_count", "server_certificate", "type"} {
				if _, ok := got[removed]; ok {
					t.Errorf("target state still has %q", removed)
				}
			}
			for k, want := range tc.want {
				if !got[k].Equal(want) {
					t.Errorf("%s = %s, want %s", k, got[k], want)
				}
			}
		})
	}

	t.Run("other source type", func(t *testing.T) {
		srv, err := acctest.ProviderFactories["axm"]()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := srv.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{}); err != nil {
			t.Fatal(err)
		}
		resp, err := srv.MoveResourceState(ctx, &tfprotov6.MoveResourceStateRequest{
			SourceProviderAddress: "registry.terraform.io/neilmartin83/axm",
			SourceTypeName:        "axm_webhook",
			SourceState:           &tfprotov6.RawState{JSON: []byte(`{"id":"x"}`)},
			TargetTypeName:        "axm_mdm_server",
		})
		if err != nil {
			t.Fatal(err)
		}
		if resp.TargetState != nil && len(resp.Diagnostics) == 0 {
			t.Fatal("moving from axm_webhook was accepted")
		}
	})
}

// modifyPlan runs the resource's ModifyPlan for an update of an existing server from priorVersion to plannedVersion with cert in config, and returns its diagnostics. terraform-plugin-testing can't assert plan warnings, so the rotation warning is checked here.
func modifyPlan(t *testing.T, s *fakeapple.Server, cert string, priorVersion, plannedVersion *int64) diag.Diagnostics {
	t.Helper()
	planned := tftypes.NewValue(tftypes.Number, nil)
	if plannedVersion != nil {
		planned = tftypes.NewValue(tftypes.Number, big.NewFloat(float64(*plannedVersion)))
	}
	return modifyPlanValue(t, s, cert, priorVersion, planned)
}

// modifyPlanValue is modifyPlan with the planned version as a raw value, so it can be unknown.
func modifyPlanValue(t *testing.T, s *fakeapple.Server, cert string, priorVersion *int64, planned tftypes.Value) diag.Diagnostics {
	t.Helper()
	ctx := context.Background()
	c, err := client.New(client.ClientOptions{
		BaseURL:    s.URL,
		TokenURL:   s.TokenURL,
		TeamID:     "BUSINESSAPI.fake-client",
		ClientID:   "BUSINESSAPI.fake-client",
		KeyID:      "fake-key",
		Scope:      "business.api",
		PrivateKey: fakeapple.PrivateKeyPEM(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	r := mdm_server.NewMdmServerResource()
	var configureResp tfresource.ConfigureResponse
	r.(tfresource.ResourceWithConfigure).Configure(ctx, tfresource.ConfigureRequest{ProviderData: c}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatalf("configure: %v", configureResp.Diagnostics)
	}
	var schemaResp tfresource.SchemaResponse
	r.Schema(ctx, tfresource.SchemaRequest{}, &schemaResp)
	sch := schemaResp.Schema
	typ := sch.Type().TerraformType(ctx).(tftypes.Object)

	version := func(v *int64) tftypes.Value {
		if v == nil {
			return tftypes.NewValue(tftypes.Number, nil)
		}
		return tftypes.NewValue(tftypes.Number, big.NewFloat(float64(*v)))
	}
	common := map[string]tftypes.Value{
		"id":                       tftypes.NewValue(tftypes.String, "SERVER1"),
		"server_name":              tftypes.NewValue(tftypes.String, "server"),
		"server_certificate_name":  tftypes.NewValue(tftypes.String, "server.pem"),
		"enable_mdm_disown_flag":   tftypes.NewValue(tftypes.Bool, true),
		"default_product_families": tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, []tftypes.Value{}),
	}
	with := func(extra map[string]tftypes.Value) tftypes.Value {
		vals := map[string]tftypes.Value{}
		for k, v := range common {
			vals[k] = v
		}
		for k, v := range extra {
			vals[k] = v
		}
		return objectWithNulls(typ, vals)
	}
	stateSha := tftypes.NewValue(tftypes.String, nil)
	if priorVersion != nil {
		stateSha = tftypes.NewValue(tftypes.String, "0000")
	}
	stateVal := with(map[string]tftypes.Value{"server_certificate_wo_version": version(priorVersion), "server_certificate_sha256": stateSha})
	planSha := stateSha
	if !planned.Equal(version(priorVersion)) {
		planSha = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	}
	planVal := with(map[string]tftypes.Value{"server_certificate_wo_version": planned, "server_certificate_sha256": planSha})
	configVal := objectWithNulls(typ, map[string]tftypes.Value{
		"server_name":                   common["server_name"],
		"server_certificate_name":       common["server_certificate_name"],
		"server_certificate_wo":         tftypes.NewValue(tftypes.String, cert),
		"server_certificate_wo_version": planned,
	})

	req := tfresource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: sch, Raw: configVal},
		State:  tfsdk.State{Schema: sch, Raw: stateVal},
		Plan:   tfsdk.Plan{Schema: sch, Raw: planVal},
	}
	resp := tfresource.ModifyPlanResponse{Plan: req.Plan}
	r.(tfresource.ResourceWithModifyPlan).ModifyPlan(ctx, req, &resp)
	return resp.Diagnostics
}

// objectWithNulls builds an object of typ from vals, with every attribute not in vals null.
func objectWithNulls(typ tftypes.Object, vals map[string]tftypes.Value) tftypes.Value {
	all := make(map[string]tftypes.Value, len(typ.AttributeTypes))
	for k, at := range typ.AttributeTypes {
		if v, ok := vals[k]; ok {
			all[k] = v
		} else {
			all[k] = tftypes.NewValue(at, nil)
		}
	}
	return tftypes.NewValue(typ, all)
}

func hasWarning(diags diag.Diagnostics, detail string) bool {
	for _, d := range diags.Warnings() {
		if d.Detail() == detail || d.Summary() == detail {
			return true
		}
	}
	return false
}
