// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

const typeName = "axm_org_device_assigned_server"

// protocolHarness drives the provider over the plugin protocol, so tests can hand Delete and Read private state that plugin-testing cannot produce.
type protocolHarness struct {
	t   *testing.T
	ctx context.Context
	srv tfprotov6.ProviderServer
	typ tftypes.Object
}

// newProtocolHarness starts a provider server configured from the environment that acctest.UseFake set.
func newProtocolHarness(t *testing.T) *protocolHarness {
	t.Helper()
	ctx := context.Background()
	srv, err := acctest.ProviderFactories["axm"]()
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := srv.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	providerType := schemas.Provider.ValueType().(tftypes.Object)
	config := dynamic(t, providerType, objectValue(providerType, nil))
	configured, err := srv.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{TerraformVersion: "1.14.0", Config: &config})
	if err != nil {
		t.Fatal(err)
	}
	failOnErrors(t, "ConfigureProvider", configured.Diagnostics)
	return &protocolHarness{t: t, ctx: ctx, srv: srv, typ: schemas.ResourceSchemas[typeName].ValueType().(tftypes.Object)}
}

// objectValue builds an object of typ with the given attribute values and every other attribute null.
func objectValue(typ tftypes.Object, values map[string]tftypes.Value) tftypes.Value {
	attrs := make(map[string]tftypes.Value, len(typ.AttributeTypes))
	for name, attrType := range typ.AttributeTypes {
		if v, ok := values[name]; ok {
			attrs[name] = v
		} else {
			attrs[name] = tftypes.NewValue(attrType, nil)
		}
	}
	return tftypes.NewValue(typ, attrs)
}

func dynamic(t *testing.T, typ tftypes.Type, v tftypes.Value) tfprotov6.DynamicValue {
	t.Helper()
	dv, err := tfprotov6.NewDynamicValue(typ, v)
	if err != nil {
		t.Fatal(err)
	}
	return dv
}

func failOnErrors(t *testing.T, call string, diags []*tfprotov6.Diagnostic) {
	t.Helper()
	for _, d := range diags {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("%s: %s: %s", call, d.Summary, d.Detail)
		}
	}
}

func hasError(diags []*tfprotov6.Diagnostic) bool {
	for _, d := range diags {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			return true
		}
	}
	return false
}

// state is a resource state for serial on serverID.
func (h *protocolHarness) state(serial, serverID string) tfprotov6.DynamicValue {
	return dynamic(h.t, h.typ, objectValue(h.typ, map[string]tftypes.Value{
		"id":            tftypes.NewValue(tftypes.String, serial),
		"serial_number": tftypes.NewValue(tftypes.String, serial),
		"mdm_server_id": tftypes.NewValue(tftypes.String, serverID),
	}))
}

// destroy applies a destroy of prior with the given private state.
func (h *protocolHarness) destroy(prior *tfprotov6.DynamicValue, private []byte) *tfprotov6.ApplyResourceChangeResponse {
	h.t.Helper()
	null := dynamic(h.t, h.typ, tftypes.NewValue(h.typ, nil))
	resp, err := h.srv.ApplyResourceChange(h.ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName:       typeName,
		PriorState:     prior,
		PlannedState:   &null,
		Config:         &null,
		PlannedPrivate: private,
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return resp
}

// stringAttr reads one string attribute from a state returned by the provider.
func (h *protocolHarness) stringAttr(dv *tfprotov6.DynamicValue, name string) string {
	h.t.Helper()
	v, err := dv.Unmarshal(h.typ)
	if err != nil {
		h.t.Fatal(err)
	}
	var attrs map[string]tftypes.Value
	if err := v.As(&attrs); err != nil {
		h.t.Fatal(err)
	}
	var s string
	if err := attrs[name].As(&s); err != nil {
		h.t.Fatal(err)
	}
	return s
}

// privateBytes encodes provider private state the way the framework stores it: a JSON object of base64-encoded JSON values.
func privateBytes(t *testing.T, values map[string]string) []byte {
	t.Helper()
	m := make(map[string][]byte, len(values))
	for k, v := range values {
		m[k] = []byte(v)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// managedServerIn decodes managed_server from private state bytes returned by the provider.
func managedServerIn(t *testing.T, private []byte) string {
	t.Helper()
	var m map[string][]byte
	if err := json.Unmarshal(private, &m); err != nil {
		t.Fatalf("decoding private state %q: %v", private, err)
	}
	var managed struct {
		MdmServerID string `json:"mdm_server_id"`
	}
	if raw, ok := m["managed_server"]; ok {
		if err := json.Unmarshal(raw, &managed); err != nil {
			t.Fatalf("decoding managed_server %q: %v", raw, err)
		}
	}
	return managed.MdmServerID
}

func TestAssignedServer_deleteWithCorruptPrivateStateSendsNothing(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	b := s.AddMdmServer("Server B")
	s.AddOrgDevice(serial1, "iPhone")
	s.SetAssigned(serial1, b)
	acctest.UseFake(t, s)

	h := newProtocolHarness(t)
	corrupt := privateBytes(t, map[string]string{"managed_server": `{"mdm_server_id":5}`})

	t.Run("delete", func(t *testing.T) {
		prior := h.state(serial1, b)
		resp := h.destroy(&prior, corrupt)
		if !hasError(resp.Diagnostics) {
			t.Fatal("expected an error diagnostic for undecodable private state")
		}
		if n := s.CountRequests(http.MethodPost, "/v1/orgDeviceActivities"); n != 0 {
			t.Errorf("destroy with corrupt private state sent %d activities", n)
		}
		if got := s.Assigned(serial1); got != b {
			t.Errorf("device on %q, want it left on %q", got, b)
		}
	})

	t.Run("read", func(t *testing.T) {
		current := h.state(serial1, a)
		resp, err := h.srv.ReadResource(h.ctx, &tfprotov6.ReadResourceRequest{TypeName: typeName, CurrentState: &current, Private: corrupt})
		if err != nil {
			t.Fatal(err)
		}
		if !hasError(resp.Diagnostics) {
			t.Fatal("expected an error diagnostic for undecodable private state")
		}
		if len(resp.Private) > 0 {
			var m map[string][]byte
			if err := json.Unmarshal(resp.Private, &m); err == nil && string(m["managed_server"]) != `{"mdm_server_id":5}` {
				t.Errorf("read overwrote corrupt managed_server with %q", m["managed_server"])
			}
		}
	})
}

func TestAssignedServer_noPrivateKeyAdoptsStateServer(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	b := s.AddMdmServer("Server B")
	s.AddOrgDevice(serial1, "iPhone")
	s.SetAssigned(serial1, b)
	acctest.UseFake(t, s)

	h := newProtocolHarness(t)
	current := h.state(serial1, a)
	read, err := h.srv.ReadResource(h.ctx, &tfprotov6.ReadResourceRequest{TypeName: typeName, CurrentState: &current})
	if err != nil {
		t.Fatal(err)
	}
	failOnErrors(t, "ReadResource", read.Diagnostics)
	if got := h.stringAttr(read.NewState, "mdm_server_id"); got != b {
		t.Errorf("refreshed mdm_server_id = %q, want Apple's %q", got, b)
	}
	if got := managedServerIn(t, read.Private); got != a {
		t.Errorf("managed_server adopted %q, want the prior state's %q", got, a)
	}

	resp := h.destroy(read.NewState, read.Private)
	failOnErrors(t, "ApplyResourceChange (destroy)", resp.Diagnostics)
	if n := s.CountRequests(http.MethodPost, "/v1/orgDeviceActivities"); n != 0 {
		t.Errorf("destroy sent %d activities for a device moved elsewhere", n)
	}
	if got := s.Assigned(serial1); got != b {
		t.Errorf("device on %q, want it left on %q", got, b)
	}
}

func TestAssignedServer_importRecordsManagedServer(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	s.AddOrgDevice(serial1, "iPhone")
	s.SetAssigned(serial1, a)
	acctest.UseFake(t, s)

	h := newProtocolHarness(t)
	resp, err := h.srv.ImportResourceState(h.ctx, &tfprotov6.ImportResourceStateRequest{TypeName: typeName, ID: serial1})
	if err != nil {
		t.Fatal(err)
	}
	failOnErrors(t, "ImportResourceState", resp.Diagnostics)
	if len(resp.ImportedResources) != 1 {
		t.Fatalf("imported %d resources, want 1", len(resp.ImportedResources))
	}
	if got := managedServerIn(t, resp.ImportedResources[0].Private); got != a {
		t.Errorf("import recorded managed_server %q, want %q", got, a)
	}
}

// planWarnings plans config against prior (nil at create) and returns the summaries of the warnings, which plugin-testing does not expose.
func (h *protocolHarness) planWarnings(prior map[string]tftypes.Value, config map[string]tftypes.Value) []string {
	h.t.Helper()
	priorState := dynamic(h.t, h.typ, tftypes.NewValue(h.typ, nil))
	proposed := map[string]tftypes.Value{}
	for k, v := range config {
		proposed[k] = v
	}
	if prior != nil {
		priorState = dynamic(h.t, h.typ, objectValue(h.typ, prior))
		proposed["id"] = prior["id"]
		proposed["mdm_migration_status"] = prior["mdm_migration_status"]
	} else {
		proposed["id"] = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
		proposed["mdm_migration_status"] = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	}
	configValue := dynamic(h.t, h.typ, objectValue(h.typ, config))
	proposedValue := dynamic(h.t, h.typ, objectValue(h.typ, proposed))
	resp, err := h.srv.PlanResourceChange(h.ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName:         typeName,
		PriorState:       &priorState,
		ProposedNewState: &proposedValue,
		Config:           &configValue,
	})
	if err != nil {
		h.t.Fatal(err)
	}
	failOnErrors(h.t, "PlanResourceChange", resp.Diagnostics)
	var warnings []string
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityWarning {
			warnings = append(warnings, d.Summary)
		}
	}
	return warnings
}

func TestAssignedServer_migrationDeadlineWarning(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	b := s.AddMdmServer("Server B")
	s.AddOrgDevice(serial1, "iPhone")
	s.SetAssigned(serial1, b)
	s.SetMdmMigrationCapable(serial1, true)
	acctest.UseFake(t, s)

	h := newProtocolHarness(t)
	str := func(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
	config := map[string]tftypes.Value{
		"serial_number":          str(serial1),
		"mdm_server_id":          str(a),
		"mdm_migration_deadline": str("2026-01-01T17:00:00Z"),
	}
	prior := func(status string) map[string]tftypes.Value {
		return map[string]tftypes.Value{
			"id":                     str(serial1),
			"serial_number":          str(serial1),
			"mdm_server_id":          str(a),
			"mdm_migration_deadline": str("2026-01-15T17:00:00Z"),
			"mdm_migration_status":   str(status),
		}
	}

	t.Run("past deadline at create", func(t *testing.T) {
		if got := h.planWarnings(nil, config); !slices.Equal(got, []string{"MDM migration deadline is in the past"}) {
			t.Errorf("warnings = %q, want the past-deadline warning", got)
		}
	})
	t.Run("changed while migrating", func(t *testing.T) {
		if got := h.planWarnings(prior("STARTED"), config); !slices.Equal(got, []string{"MDM migration deadline is in the past"}) {
			t.Errorf("warnings = %q, want the past-deadline warning", got)
		}
	})
	t.Run("changed after SUCCESS", func(t *testing.T) {
		if got := h.planWarnings(prior("SUCCESS"), config); len(got) != 0 {
			t.Errorf("warnings = %q, want none once the migration succeeded", got)
		}
	})
}
