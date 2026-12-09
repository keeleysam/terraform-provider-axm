// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

func newClient(t *testing.T, s *fakeapple.Server) *client.Client {
	t.Helper()
	c, err := client.New(client.ClientOptions{
		BaseURL:           s.URL,
		TokenURL:          s.TokenURL,
		TeamID:            "BUSINESSAPI.fake-team",
		ClientID:          "BUSINESSAPI.fake-client",
		KeyID:             "fake-key",
		Scope:             "business.api",
		PrivateKey:        fakeapple.PrivateKeyPEM(t),
		RequestsPerSecond: 1000,
	})
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

func apiError(t *testing.T, err error) *client.APIError {
	t.Helper()
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T: %v", err, err)
	}
	return apiErr
}

func patchFamilies(ctx context.Context, c *client.Client, id string, families ...client.MdmServerProductFamily) (*client.MdmServer, error) {
	return c.UpdateMdmServer(ctx, client.MdmServerUpdateRequest{
		Data: client.MdmServerUpdateRequestData{
			Type:       "mdmServers",
			ID:         id,
			Attributes: client.MdmServerUpdateAttributes{DefaultProductFamilies: &families},
		},
	})
}

func assertionFor(t *testing.T, audience string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.RegisteredClaims{
		Issuer:    "BUSINESSAPI.fake-team",
		Subject:   "BUSINESSAPI.fake-client",
		Audience:  jwt.ClaimStrings{audience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(5 * time.Minute)),
	})
	token.Header["kid"] = "fake-key"
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func postTokenRaw(t *testing.T, s *fakeapple.Server, assertion string) *http.Response {
	t.Helper()
	form := url.Values{
		"grant_type":            {"client_credentials"},
		"client_id":             {"BUSINESSAPI.fake-client"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {assertion},
		"scope":                 {"business.api"},
	}
	resp, err := http.PostForm(s.TokenURL, form)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func postToken(t *testing.T, s *fakeapple.Server, assertion string) (int, map[string]any) {
	t.Helper()
	resp := postTokenRaw(t, s, assertion)
	defer func() { _ = resp.Body.Close() }()
	var body map[string]any
	if err := json.UnmarshalRead(resp.Body, &body); err != nil {
		t.Fatalf("decode token response: %v", err)
	}
	return resp.StatusCode, body
}

func bearer(t *testing.T, s *fakeapple.Server) string {
	t.Helper()
	status, body := postToken(t, s, assertionFor(t, "https://account.apple.com/auth/oauth2/v2/token"))
	if status != http.StatusOK {
		t.Fatalf("token endpoint returned %d: %v", status, body)
	}
	return body["access_token"].(string)
}

func rawGet(t *testing.T, s *fakeapple.Server, token, pathAndQuery string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, s.URL+pathAndQuery, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body
}

func TestFakeDefaultsConflict(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()

	holder := s.AddMdmServer("holder", "APPLE_TV")
	other := s.AddMdmServer("other")

	_, err := patchFamilies(ctx, c, other, client.MdmServerProductFamilyAppleTV)
	if !client.IsConflict(err) {
		t.Fatalf("expected 409, got %v", err)
	}
	apiErr := apiError(t, err)
	if apiErr.Code != "STATE_ERROR" {
		t.Errorf("code = %q, want STATE_ERROR", apiErr.Code)
	}
	wantDetail := "FAILED_PRECONDITION: Product family AppleTV is already assigned to server " + holder
	if apiErr.Detail != wantDetail {
		t.Errorf("detail = %q, want %q", apiErr.Detail, wantDetail)
	}
	if got := s.MdmServer(other).Families; got != nil {
		t.Errorf("refused PATCH changed families to %v", got)
	}

	cleared, err := c.ClearMdmServerDefaultFamilies(ctx, holder)
	if err != nil {
		t.Fatalf("clear: %v", err)
	}
	if cleared.Attributes.DefaultProductFamilies != nil {
		t.Errorf("PATCH [] response families = %#v, want null", cleared.Attributes.DefaultProductFamilies)
	}
	read, err := c.GetMdmServer(ctx, holder, nil)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if read.Attributes.DefaultProductFamilies != nil {
		t.Errorf("families read back as %#v after PATCH [], want null", read.Attributes.DefaultProductFamilies)
	}

	updated, err := patchFamilies(ctx, c, other, client.MdmServerProductFamilyAppleTV, client.MdmServerProductFamilyMac)
	if err != nil {
		t.Fatalf("PATCH after clearing holder: %v", err)
	}
	want := []client.MdmServerProductFamily{"APPLE_TV", "MAC"}
	if !slices.Equal(updated.Attributes.DefaultProductFamilies, want) {
		t.Errorf("families = %v, want %v", updated.Attributes.DefaultProductFamilies, want)
	}
	if got := s.MdmServer(other).Families; !slices.Equal(got, []string{"APPLE_TV", "MAC"}) {
		t.Errorf("fake state families = %v", got)
	}
}

func TestFakeDeleteRefusedWithDevices(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()

	id := s.AddMdmServer("busy")
	s.AddOrgDevice("F4GX2FTFJC6F", "iPhone")
	s.SetAssigned("F4GX2FTFJC6F", id)

	err := c.DeleteMdmServer(ctx, id)
	if !client.IsConflict(err) {
		t.Fatalf("expected 409 with a device assigned, got %v", err)
	}
	if code := apiError(t, err).Code; code != "STATE_ERROR" {
		t.Errorf("code = %q, want STATE_ERROR", code)
	}
	if s.MdmServer(id).Deleted {
		t.Fatal("server deleted despite the 409")
	}

	s.SetAssigned("F4GX2FTFJC6F", "")
	if _, err := patchFamilies(ctx, c, id, client.MdmServerProductFamilyIPhone); err != nil {
		t.Fatalf("set families: %v", err)
	}
	if err := c.DeleteMdmServer(ctx, id); !client.IsConflict(err) {
		t.Fatalf("expected 409 while families are set, got %v", err)
	}

	if _, err := c.ClearMdmServerDefaultFamilies(ctx, id); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if err := c.DeleteMdmServer(ctx, id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if !s.MdmServer(id).Deleted {
		t.Error("server not marked deleted")
	}
	if _, err := c.GetMdmServer(ctx, id, nil); !client.IsNotFound(err) {
		t.Errorf("GET after delete: expected 404, got %v", err)
	}
	servers, err := c.GetMdmServers(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 0 {
		t.Errorf("deleted server still listed: %v", servers)
	}
}

func TestFakeAssignedServer404(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()

	id := s.AddMdmServer("target")
	s.AddOrgDevice("FFNX66MNJC6C", "iPhone")

	if _, err := c.GetOrgDeviceAssignedServerID(ctx, "FFNX66MNJC6C"); !client.IsNotFound(err) {
		t.Fatalf("unassigned device: expected 404, got %v", err)
	}
	if _, err := c.GetOrgDeviceAssignedServerID(ctx, "NOSUCHSERIAL"); !client.IsNotFound(err) {
		t.Fatalf("unknown device: expected 404, got %v", err)
	}

	s.SetAssigned("FFNX66MNJC6C", id)
	linkage, err := c.GetOrgDeviceAssignedServerID(ctx, "FFNX66MNJC6C")
	if err != nil {
		t.Fatalf("assigned device: %v", err)
	}
	if linkage.ID != id || linkage.Type != "mdmServers" {
		t.Errorf("linkage = %+v, want mdmServers/%s", linkage, id)
	}
	device, err := c.GetOrgDevice(ctx, "FFNX66MNJC6C", nil)
	if err != nil {
		t.Fatal(err)
	}
	if device.Attributes.Status != "ASSIGNED" || device.Attributes.ProductFamily != "iPhone" {
		t.Errorf("device attributes = %+v", device.Attributes)
	}
	serials, err := c.GetMdmServerDeviceIDs(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(serials, []string{"FFNX66MNJC6C"}) {
		t.Errorf("server devices = %v", serials)
	}
}

func TestFakeActivityLifecycle(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()

	id := s.AddMdmServer("target")
	s.AddOrgDevice("C8RX80M0JC6C", "iPhone")

	created, err := c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityAssignDevices, []string{"C8RX80M0JC6C"}, client.WithMdmServer(id))
	if err != nil {
		t.Fatalf("create activity: %v", err)
	}
	if created.Attributes.Status != "IN_PROGRESS" || created.Attributes.SubStatus != "SUBMITTED" {
		t.Errorf("created status = %s/%s, want IN_PROGRESS/SUBMITTED", created.Attributes.Status, created.Attributes.SubStatus)
	}
	if created.Attributes.DownloadURL != "" || created.Attributes.CompletedDateTime != "" {
		t.Errorf("created activity already has completion fields: %+v", created.Attributes)
	}

	first, err := c.GetOrgDeviceActivity(ctx, created.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.Attributes.Status != "IN_PROGRESS" {
		t.Errorf("first poll status = %s, want IN_PROGRESS", first.Attributes.Status)
	}
	if got := s.Assigned("C8RX80M0JC6C"); got != "" {
		t.Errorf("device assigned to %q before the activity completed", got)
	}

	second, err := c.GetOrgDeviceActivity(ctx, created.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if second.Attributes.Status != "COMPLETED" || second.Attributes.SubStatus != "COMPLETED_WITH_SUCCESS" {
		t.Errorf("second poll = %s/%s, want COMPLETED/COMPLETED_WITH_SUCCESS", second.Attributes.Status, second.Attributes.SubStatus)
	}
	if second.Attributes.CompletedDateTime == "" || second.Attributes.DownloadURL == "" {
		t.Errorf("completed activity lacks completedDateTime or downloadUrl: %+v", second.Attributes)
	}
	if got := s.Assigned("C8RX80M0JC6C"); got != id {
		t.Errorf("Assigned = %q, want %q", got, id)
	}

	resp, err := http.Get(second.Attributes.DownloadURL)
	if err != nil {
		t.Fatal(err)
	}
	log, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(log), "C8RX80M0JC6C,SUCCESS") {
		t.Errorf("activity log does not report the device as SUCCESS:\n%s", log)
	}

	unassign, err := c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityUnassignDevices, []string{"C8RX80M0JC6C"}, client.WithMdmServer(id))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := c.GetOrgDeviceActivity(ctx, unassign.ID, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Assigned("C8RX80M0JC6C"); got != "" {
		t.Errorf("still assigned to %q after UNASSIGN_DEVICES", got)
	}

	status, body := rawGet(t, s, bearer(t, s), "/v1/orgDeviceActivities")
	if status != http.StatusForbidden || !strings.Contains(string(body), "GET_COLLECTION") {
		t.Errorf("activity collection GET = %d %s, want 403 GET_COLLECTION", status, body)
	}
	if _, err := c.GetOrgDeviceActivity(ctx, "no-such-activity", nil); !client.IsNotFound(err) {
		t.Errorf("unknown activity: expected 404, got %v", err)
	}
	if n := s.CountRequests(http.MethodPost, "/v1/orgDeviceActivities"); n != 2 {
		t.Errorf("CountRequests(POST activities) = %d, want 2", n)
	}
}

func TestFakeActivityFailureOutcome(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()

	id := s.AddMdmServer("target")
	s.AddOrgDevice("C6KVCBFDJC6C", "iPhone")
	s.SetActivityOutcome("COMPLETED_WITH_FAILURE")

	created, err := c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityAssignDevices, []string{"C6KVCBFDJC6C"}, client.WithMdmServer(id))
	if err != nil {
		t.Fatal(err)
	}
	var done *client.OrgDeviceActivity
	for range 2 {
		if done, err = c.GetOrgDeviceActivity(ctx, created.ID, nil); err != nil {
			t.Fatal(err)
		}
	}
	if done.Attributes.Status != "COMPLETED" || done.Attributes.SubStatus != "COMPLETED_WITH_FAILURE" {
		t.Errorf("status = %s/%s", done.Attributes.Status, done.Attributes.SubStatus)
	}
	if got := s.Assigned("C6KVCBFDJC6C"); got != "" {
		t.Errorf("failed activity assigned the device to %q", got)
	}
	resp, err := http.Get(done.Attributes.DownloadURL)
	if err != nil {
		t.Fatal(err)
	}
	log, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(log), "C6KVCBFDJC6C,FAILED") {
		t.Errorf("activity log does not report the failure:\n%s", log)
	}
}

func TestFakeMigrationActivities(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()

	source := s.AddMdmServer("source")
	dest := s.AddMdmServer("destination")
	s.AddOrgDevice("FFNX66MNJC6C", "iPhone")
	s.AddOrgDevice("FFNY13T6JC6C", "iPhone")
	for _, serial := range []string{"FFNX66MNJC6C", "FFNY13T6JC6C"} {
		s.SetAssigned(serial, source)
	}
	s.SetMdmMigrationCapable("FFNX66MNJC6C", true)

	run := func(activityType client.OrgDeviceActivityType, serials []string, opts ...client.ActivityOption) error {
		t.Helper()
		created, err := c.CreateOrgDeviceActivity(ctx, activityType, serials, opts...)
		if err != nil {
			return err
		}
		_, err = c.WaitForOrgDeviceActivity(ctx, created.ID, time.Millisecond)
		return err
	}

	deadline := time.Now().Add(30 * 24 * time.Hour).Truncate(time.Second)
	sent := deadline.In(time.FixedZone("EST", -5*3600)).Format(time.RFC3339)
	apple := deadline.UTC().Format("2006-01-02T15:04:05.000Z")

	err := run(client.OrgDeviceActivityAssignWithMDMMigrationDeadline, []string{"FFNX66MNJC6C", "FFNY13T6JC6C"}, client.WithMdmServer(dest), client.WithMigrationDeadline(sent))
	var actErr *client.ActivityError
	if !errors.As(err, &actErr) || actErr.SubStatus != "COMPLETED_WITH_ERROR" {
		t.Fatalf("expected COMPLETED_WITH_ERROR for a batch with an incapable device, got %v", err)
	}
	if !strings.Contains(actErr.Log, "FFNY13T6JC6C") || strings.Contains(actErr.Log, "FFNX66MNJC6C") {
		t.Errorf("log should name only the incapable device: %q", actErr.Log)
	}
	if got := s.Assigned("FFNX66MNJC6C"); got != dest {
		t.Errorf("capable device on %q, want %q", got, dest)
	}
	if got := s.Assigned("FFNY13T6JC6C"); got != source {
		t.Errorf("incapable device moved to %q", got)
	}
	dev, err := c.GetOrgDevice(ctx, "FFNX66MNJC6C", nil)
	if err != nil {
		t.Fatal(err)
	}
	if a := dev.Attributes; !a.IsMdmMigrationCapable || a.MdmMigrationStatus != "REQUESTED" || a.MdmMigrationDeadlineDateTime != apple {
		t.Errorf("migrating device attributes = capable %v, status %q, deadline %q", a.IsMdmMigrationCapable, a.MdmMigrationStatus, a.MdmMigrationDeadlineDateTime)
	}
	if all := s.Activities(); len(all) != 1 || all[0].Deadline != sent || all[0].ServerID != dest || all[0].SubStatus != "COMPLETED_WITH_ERROR" {
		t.Errorf("Activities() = %+v", all)
	}

	later := deadline.Add(24 * time.Hour)
	if err := run(client.OrgDeviceActivityUpdateMDMMigrationDeadline, []string{"FFNX66MNJC6C"}, client.WithMigrationDeadline(later.Format(time.RFC3339))); err != nil {
		t.Fatalf("update deadline: %v", err)
	}
	if got := s.MdmMigration("FFNX66MNJC6C").Deadline; got != later.UTC().Format("2006-01-02T15:04:05.000Z") {
		t.Errorf("deadline after update = %q", got)
	}
	if err := run(client.OrgDeviceActivityUpdateMDMMigrationDeadline, []string{"FFNY13T6JC6C"}, client.WithMigrationDeadline(later.Format(time.RFC3339))); !errors.As(err, &actErr) {
		t.Errorf("update for a device that is not migrating should fail, got %v", err)
	}

	if err := run(client.OrgDeviceActivityCancelMDMMigration, []string{"FFNX66MNJC6C"}); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if got := s.Assigned("FFNX66MNJC6C"); got != source {
		t.Errorf("canceled device on %q, want it back on %q", got, source)
	}
	if m := s.MdmMigration("FFNX66MNJC6C"); m.Status != "" || m.Deadline != "" || !m.Capable {
		t.Errorf("migration after cancel = %+v", m)
	}

	conflict := func(name string, err error) {
		t.Helper()
		if apiErr := apiError(t, err); apiErr.StatusCode != http.StatusConflict {
			t.Errorf("%s: status %d, want 409", name, apiErr.StatusCode)
		}
	}
	_, err = c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityAssignDevices, []string{"FFNX66MNJC6C"}, client.WithMdmServer(dest), client.WithMigrationDeadline(sent))
	conflict("deadline on ASSIGN_DEVICES", err)
	_, err = c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityAssignWithMDMMigrationDeadline, []string{"FFNX66MNJC6C"}, client.WithMdmServer(dest))
	conflict("migration without a deadline", err)
	_, err = c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityAssignWithMDMMigrationDeadline, []string{"FFNX66MNJC6C"}, client.WithMdmServer(dest), client.WithMigrationDeadline(time.Now().Add(91*24*time.Hour).Format(time.RFC3339)))
	conflict("deadline beyond 90 days", err)
	_, err = c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityReleaseDevices, []string{"FFNX66MNJC6C"}, client.WithMdmServer(dest))
	conflict("mdmServer on RELEASE_DEVICES", err)
	_, err = c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityReleaseDevices, []string{"FFNX66MNJC6C"}, client.WithMigrationDeadline(sent))
	conflict("deadline on RELEASE_DEVICES", err)
	_, err = c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityType("SOMETHING_ELSE"), []string{"FFNX66MNJC6C"})
	conflict("unknown activity type", err)
}

func TestFakeReleaseActivity(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()

	server := s.AddMdmServer("target")
	s.AddOrgDevice("C8RX80M0JC6C", "iPhone")
	s.AddOrgDevice("C6KVCBFDJC6C", "iPhone")
	s.AddOrgDevice("FFNY13T6JC6C", "iPhone")
	s.SetAssigned("C8RX80M0JC6C", server)
	s.AddMdmDevice(fakeapple.MdmDevice{SerialNumber: "C8RX80M0JC6C", ProductFamily: "PRODUCT_FAMILY_IPHONE", Platform: "PLATFORM_IOS"})
	bp := s.AddBlueprint("fleet", map[string][]string{"orgDevices": {"C8RX80M0JC6C", "FFNY13T6JC6C"}})

	release := func(serials ...string) error {
		t.Helper()
		created, err := c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityReleaseDevices, serials)
		if err != nil {
			t.Fatalf("create RELEASE_DEVICES: %v", err)
		}
		_, err = c.WaitForOrgDeviceActivity(ctx, created.ID, time.Millisecond)
		return err
	}
	if err := release("C8RX80M0JC6C", "C6KVCBFDJC6C"); err != nil {
		t.Fatalf("release: %v", err)
	}

	dev, err := c.GetOrgDevice(ctx, "C8RX80M0JC6C", nil)
	if err != nil {
		t.Fatalf("a released device can still be read by serial number: %v", err)
	}
	if dev.Attributes.ReleasedFromOrgDateTime == "" || dev.Attributes.Status != "UNASSIGNED" {
		t.Errorf("released device = status %q, releasedFromOrgDateTime %q", dev.Attributes.Status, dev.Attributes.ReleasedFromOrgDateTime)
	}
	if got := s.Assigned("C8RX80M0JC6C"); got != "" {
		t.Errorf("released device still assigned to %q", got)
	}
	if _, err := c.GetMdmDeviceDetail(ctx, "C8RX80M0JC6C", nil); !client.IsNotFound(err) {
		t.Errorf("released device is still enrolled in built-in device management: %v", err)
	}
	if got := s.Blueprint(bp).Relationships["orgDevices"]; !slices.Equal(got, []string{"FFNY13T6JC6C"}) {
		t.Errorf("blueprint members after release = %v, want only the device that was not released", got)
	}
	untouched, err := c.GetOrgDevice(ctx, "FFNY13T6JC6C", nil)
	if err != nil || untouched.Attributes.ReleasedFromOrgDateTime != "" {
		t.Errorf("a device outside the activity changed: %v %+v", err, untouched)
	}
	devices, err := c.GetOrgDevices(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, d := range devices {
		listed = append(listed, d.ID)
	}
	if !slices.Equal(listed, []string{"FFNY13T6JC6C"}) {
		t.Errorf("released devices must leave the list, got %v", listed)
	}

	// A second release of a released device fails on its own, next to one that succeeds.
	var actErr *client.ActivityError
	if err := release("C8RX80M0JC6C", "FFNY13T6JC6C"); !errors.As(err, &actErr) || actErr.SubStatus != "COMPLETED_WITH_ERROR" || !strings.Contains(actErr.Log, "C8RX80M0JC6C") || strings.Contains(actErr.Log, "FFNY13T6JC6C") {
		t.Errorf("expected COMPLETED_WITH_ERROR naming only the already released device, got %v", err)
	}
	if got := s.Blueprint(bp).Relationships["orgDevices"]; len(got) != 0 {
		t.Errorf("the device that qualified should have left the blueprint, got %v", got)
	}

	// A forced failure releases nothing.
	s.SetActivityOutcome("COMPLETED_WITH_FAILURE")
	s.AddOrgDevice("FFNX66MNJC6C", "iPhone")
	if err := release("FFNX66MNJC6C"); !errors.As(err, &actErr) {
		t.Errorf("expected an ActivityError, got %v", err)
	}
	if dev, err := c.GetOrgDevice(ctx, "FFNX66MNJC6C", nil); err != nil || dev.Attributes.ReleasedFromOrgDateTime != "" {
		t.Errorf("a failed release changed the device: %v %+v", err, dev)
	}
}

func TestFakeHeldActivities(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()

	s.AddOrgDevice("C8RX80M0JC6C", "iPhone")
	s.HoldActivities(true)
	created, err := c.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityReleaseDevices, []string{"C8RX80M0JC6C"})
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		got, err := c.GetOrgDeviceActivity(ctx, created.ID, nil)
		if err != nil || got.Attributes.Status != "IN_PROGRESS" {
			t.Fatalf("held activity = %+v, %v", got, err)
		}
	}
	s.HoldActivities(false)
	if got, err := c.GetOrgDeviceActivity(ctx, created.ID, nil); err != nil || got.Attributes.Status != "COMPLETED" {
		t.Errorf("released activity = %+v, %v", got, err)
	}
}

func TestFakeMdmServerLifecycle(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()

	cert := client.MdmServerCertificate{Name: "fleet.pem", Data: "LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0t"}
	created, err := c.CreateMdmServer(ctx, client.MdmServerCreateRequest{
		Data: client.MdmServerCreateRequestData{
			Type:       "mdmServers",
			Attributes: client.MdmServerCreateAttributes{ServerName: "fleet", ServerCertificate: cert},
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	a := created.Attributes
	if a.ServerName != "fleet" || a.ServerType != "MDM" || a.Status == nil || *a.Status != "ACTIVE" {
		t.Errorf("created attributes = %+v", a)
	}
	if a.EnableMdmDisownFlag == nil || !*a.EnableMdmDisownFlag {
		t.Error("enableMdmDisownFlag should default to true")
	}
	if a.DefaultProductFamilies != nil || a.LastConnectedDateTime != nil || a.LastConnectedIp != nil {
		t.Errorf("new server should have null families and last-connected fields: %+v", a)
	}
	if a.CreatedDateTime == "" || a.UpdatedDateTime == "" {
		t.Error("timestamps missing")
	}

	name := "fleet-renamed"
	disown := false
	if _, err := c.UpdateMdmServer(ctx, client.MdmServerUpdateRequest{Data: client.MdmServerUpdateRequestData{
		Type: "mdmServers", ID: created.ID,
		Attributes: client.MdmServerUpdateAttributes{ServerName: &name, EnableMdmDisownFlag: &disown},
	}}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	state := s.MdmServer(created.ID)
	if state.Name != name || state.DisownFlag || state.CertificatePatches != 0 {
		t.Errorf("after rename state = %+v", state)
	}

	for range 2 {
		if _, err := c.UpdateMdmServer(ctx, client.MdmServerUpdateRequest{Data: client.MdmServerUpdateRequestData{
			Type: "mdmServers", ID: created.ID,
			Attributes: client.MdmServerUpdateAttributes{ServerCertificate: &cert},
		}}); err != nil {
			t.Fatalf("certificate PATCH: %v", err)
		}
	}
	if got := s.MdmServer(created.ID).CertificatePatches; got != 2 {
		t.Errorf("CertificatePatches = %d, want 2 (identical certificates still count)", got)
	}

	servers, err := c.GetMdmServers(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].Attributes.ServerName != name {
		t.Errorf("list = %+v", servers)
	}

	tok := bearer(t, s)
	status, body := rawGet(t, s, tok, "/v1/mdmServers?fields%5BmdmServers%5D=serverName,deviceCount")
	if status != http.StatusBadRequest || !strings.Contains(string(body), "PARAMETER_ERROR.INVALID") {
		t.Errorf("deviceCount sparse field = %d %s, want 400 PARAMETER_ERROR.INVALID", status, body)
	}

	if _, err := patchFamilies(ctx, c, created.ID, "TOASTER"); err == nil {
		t.Error("unknown product family accepted")
	}
}

func TestFakeAuthAndPagination(t *testing.T) {
	s := fakeapple.New(t)
	for _, serial := range []string{"F4GX2FTFJC6F", "FFNX66MNJC6C", "C8RX80M0JC6C"} {
		s.AddOrgDevice(serial, "iPhone")
	}

	if status, _ := rawGet(t, s, "", "/v1/orgDevices"); status != http.StatusUnauthorized {
		t.Errorf("no bearer: status %d, want 401", status)
	}
	if status, _ := rawGet(t, s, "not-a-token", "/v1/orgDevices"); status != http.StatusUnauthorized {
		t.Errorf("bad bearer: status %d, want 401", status)
	}
	if status, body := postToken(t, s, assertionFor(t, "https://account.apple.com/auth/oauth2/token")); status != http.StatusBadRequest || body["error"] != "invalid_client" {
		t.Errorf("wrong audience: %d %v, want 400 invalid_client", status, body)
	}

	tok := bearer(t, s)
	var page struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Meta struct {
			Paging struct {
				Limit      int    `json:"limit"`
				NextCursor string `json:"nextCursor"`
			} `json:"paging"`
		} `json:"meta"`
	}
	status, body := rawGet(t, s, tok, "/v1/orgDevices?limit=2")
	if status != http.StatusOK {
		t.Fatalf("page 1: %d %s", status, body)
	}
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 2 || page.Meta.Paging.Limit != 2 || page.Meta.Paging.NextCursor == "" {
		t.Fatalf("page 1 = %s", body)
	}
	_, body = rawGet(t, s, tok, "/v1/orgDevices?limit=2&cursor="+url.QueryEscape(page.Meta.Paging.NextCursor))
	page.Data, page.Meta.Paging.NextCursor = nil, ""
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 1 || page.Meta.Paging.NextCursor != "" {
		t.Errorf("page 2 = %s", body)
	}

	c := newClient(t, s)
	devices, err := c.GetOrgDevicesBySerialNumbers(context.Background(), []string{"F4GX2FTFJC6F", "C8RX80M0JC6C"})
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Errorf("filter[serialNumber] returned %d devices", len(devices))
	}
	if n := s.CountRequests(http.MethodGet, "/v1/orgDevices"); n != 5 {
		t.Errorf("CountRequests(GET /v1/orgDevices) = %d, want 5", n)
	}
	reqs := s.Requests()
	if last := reqs[len(reqs)-1]; last.Method != http.MethodGet || last.Path != "/v1/orgDevices" {
		t.Errorf("last request = %+v", last)
	}
}

func TestFakeThrottleTokens(t *testing.T) {
	s := fakeapple.New(t)
	s.ThrottleTokens(2, "7")
	assertion := assertionFor(t, "https://account.apple.com/auth/oauth2/v2/token")

	for i := range 2 {
		resp := postTokenRaw(t, s, assertion)
		var body map[string]any
		_ = json.UnmarshalRead(resp.Body, &body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "7" ||
			body["error"] != "invalid_request" || body["error_description"] != "Too many requests" {
			t.Errorf("throttled request %d: %d Retry-After=%q %v", i, resp.StatusCode, resp.Header.Get("Retry-After"), body)
		}
	}
	if status, body := postToken(t, s, assertion); status != http.StatusOK || body["access_token"] == nil {
		t.Errorf("request after the throttle: %d %v, want 200 with a token", status, body)
	}
	if got := s.TokenRequests(); got != 3 {
		t.Errorf("TokenRequests = %d, want 3", got)
	}

	s.ThrottleTokens(1, "")
	if resp := postTokenRaw(t, s, assertion); resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "" {
		t.Errorf("throttle without retryAfter: %d Retry-After=%q", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
}

func blueprintRels(rels map[string][]string) *client.BlueprintRelationshipsRequest {
	out := &client.BlueprintRelationshipsRequest{}
	data := func(rel string) *client.BlueprintRelationshipData {
		ids, ok := rels[rel]
		if !ok {
			return nil
		}
		d := &client.BlueprintRelationshipData{}
		for _, id := range ids {
			d.Data = append(d.Data, client.Data{Type: rel, ID: id})
		}
		return d
	}
	out.Apps, out.OrgDevices, out.Users = data("apps"), data("orgDevices"), data("users")
	return out
}

func TestFakeBlueprintLifecycle(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()
	create := func(rels map[string][]string) (*client.Blueprint, error) {
		return c.CreateBlueprint(ctx, client.BlueprintCreateRequest{Data: client.BlueprintCreateRequestData{
			Type:          "blueprints",
			Attributes:    client.BlueprintCreateAttributes{Name: "bp"},
			Relationships: blueprintRels(rels),
		}})
	}

	_, err := create(map[string][]string{"apps": {"a1"}})
	apiErr := apiError(t, err)
	if apiErr.StatusCode != http.StatusConflict || apiErr.Code != "ENTITY_ERROR.RELATIONSHIP.INVALID.MISSING_MEMBERS" || !strings.Contains(apiErr.Detail, "At least one must be provided.") {
		t.Errorf("create without members = %+v, want 409 MISSING_MEMBERS", apiErr)
	}

	_, err = create(map[string][]string{"orgDevices": {"SERIAL1"}})
	apiErr = apiError(t, err)
	if apiErr.StatusCode != http.StatusConflict || apiErr.Code != "ENTITY_ERROR.RELATIONSHIP.INVALID.MISSING_RESOURCES" || !strings.Contains(apiErr.Detail, "'apps/packages/configurations' resource. At least one must be provided.") {
		t.Errorf("create without apps, packages or configurations = %+v, want 409 MISSING_RESOURCES", apiErr)
	}

	bp, err := create(map[string][]string{"apps": {"a1"}, "orgDevices": {"SERIAL1"}})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if bp.Attributes.Name != "bp" || bp.Attributes.Status != client.BlueprintStatusActive {
		t.Errorf("created = %+v", bp.Attributes)
	}

	if err := c.UpdateBlueprintRelationship(ctx, bp.ID, "apps", "apps", http.MethodPost, []string{"a2", "a1"}); err != nil {
		t.Fatalf("add apps: %v", err)
	}
	if err := c.UpdateBlueprintRelationship(ctx, bp.ID, "apps", "apps", http.MethodDelete, []string{"a1"}); err != nil {
		t.Fatalf("remove apps: %v", err)
	}
	if err := c.UpdateBlueprintRelationship(ctx, bp.ID, "apps", "users", http.MethodPost, []string{"u1"}); err == nil {
		t.Error("member of the wrong type accepted")
	}
	s.AttachToBlueprint(bp.ID, "users", "u1")
	got, err := c.GetBlueprintRelationshipIDs(ctx, bp.ID, "apps")
	if err != nil || !slices.Equal(got, []string{"a2"}) {
		t.Errorf("apps = %v, %v; want [a2]", got, err)
	}
	if users := s.Blueprint(bp.ID).Relationships["users"]; !slices.Equal(users, []string{"u1"}) {
		t.Errorf("users = %v", users)
	}

	s.LagNextBlueprintWrite(bp.ID)
	if err := c.UpdateBlueprintRelationship(ctx, bp.ID, "apps", "apps", http.MethodPost, []string{"a3"}); err != nil {
		t.Fatal(err)
	}
	for i, want := range [][]string{{"a2"}, {"a2", "a3"}} {
		got, err := c.GetBlueprintRelationshipIDs(ctx, bp.ID, "apps")
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("read %d after lagged write = %v, %v; want %v", i+1, got, err, want)
		}
	}

	if err := c.DeleteBlueprint(ctx, bp.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if !s.Blueprint(bp.ID).Deleted {
		t.Error("blueprint not marked deleted")
	}
	if _, err := c.GetBlueprint(ctx, bp.ID, nil); !client.IsNotFound(err) {
		t.Errorf("GET after delete = %v, want 404", err)
	}
}

const fakeProfile = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>PayloadVersion</key>
	<integer>1</integer>
	<key>PayloadDisplayName</key>
	<string>Fake</string>
</dict>
</plist>
`

func TestFakeConfigurationLifecycle(t *testing.T) {
	ctx := context.Background()
	s := fakeapple.New(t)
	c := newClient(t, s)

	create := func(attrs client.ConfigurationCreateRequestAttributes) (*client.Configuration, error) {
		return c.CreateConfiguration(ctx, client.ConfigurationCreateRequest{Data: client.ConfigurationCreateRequestData{Type: "configurations", Attributes: attrs}})
	}
	if _, err := create(client.ConfigurationCreateRequestAttributes{Type: "WIFI", Name: "x", CustomSettingsValues: client.CustomSettingsValues{ConfigurationProfile: fakeProfile, Filename: "x.mobileconfig"}}); err == nil || apiError(t, err).Code != "ENTITY_ERROR.ATTRIBUTE.INVALID" {
		t.Fatalf("non-custom type: err = %v, want ENTITY_ERROR.ATTRIBUTE.INVALID", err)
	}
	if _, err := create(client.ConfigurationCreateRequestAttributes{Type: "CUSTOM_SETTING", Name: "x", CustomSettingsValues: client.CustomSettingsValues{Filename: "x.mobileconfig"}}); err == nil || apiError(t, err).Code != "ENTITY_ERROR.ATTRIBUTE.REQUIRED" {
		t.Fatalf("missing profile: err = %v, want ENTITY_ERROR.ATTRIBUTE.REQUIRED", err)
	}
	if _, err := create(client.ConfigurationCreateRequestAttributes{Type: "CUSTOM_SETTING", Name: "x", CustomSettingsValues: client.CustomSettingsValues{ConfigurationProfile: "not a plist <", Filename: "x.mobileconfig"}}); err == nil || apiError(t, err).Code != "ENTITY_ERROR.ATTRIBUTE.INVALID" {
		t.Fatalf("bad profile: err = %v, want ENTITY_ERROR.ATTRIBUTE.INVALID", err)
	}
	if _, err := create(client.ConfigurationCreateRequestAttributes{Type: "CUSTOM_SETTING", Name: "x", CustomSettingsValues: client.CustomSettingsValues{ConfigurationProfile: fakeProfile, Filename: "x.plist"}}); err == nil || apiError(t, err).Code != "ENTITY_ERROR.ATTRIBUTE.INVALID" {
		t.Fatalf("filename without .mobileconfig: err = %v, want ENTITY_ERROR.ATTRIBUTE.INVALID", err)
	}
	generated, err := create(client.ConfigurationCreateRequestAttributes{Type: "CUSTOM_SETTING", Name: "x", CustomSettingsValues: client.CustomSettingsValues{ConfigurationProfile: fakeProfile}})
	if err != nil {
		t.Fatalf("create without a filename: %v", err)
	}
	if want := generated.ID + ".mobileconfig"; generated.Attributes.CustomSettingsValues == nil || generated.Attributes.CustomSettingsValues.Filename != want {
		t.Fatalf("create without a filename returned %+v, want filename %q", generated.Attributes.CustomSettingsValues, want)
	}

	created, err := create(client.ConfigurationCreateRequestAttributes{
		Type: "CUSTOM_SETTING", Name: "cfg", ConfiguredForPlatforms: []client.ConfigurationPlatform{"PLATFORM_IOS", "PLATFORM_MACOS"},
		CustomSettingsValues: client.CustomSettingsValues{ConfigurationProfile: fakeProfile, Filename: "cfg.mobileconfig"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.GetConfiguration(ctx, created.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Attributes.Type != "CUSTOM_SETTING" || got.Attributes.CustomSettingsValues == nil || got.Attributes.CustomSettingsValues.ConfigurationProfile != fakeProfile || len(got.Attributes.ConfiguredForPlatforms) != 2 {
		t.Fatalf("read back %+v", got.Attributes)
	}

	update := func(attrs client.ConfigurationUpdateRequestAttributes) error {
		_, err := c.UpdateConfiguration(ctx, client.ConfigurationUpdateRequest{Data: client.ConfigurationUpdateRequestData{Type: "configurations", ID: created.ID, Attributes: attrs}})
		return err
	}
	name := "renamed"
	if err := update(client.ConfigurationUpdateRequestAttributes{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if st := s.Configuration(created.ID); st.Name != "renamed" || len(st.Platforms) != 2 {
		t.Fatalf("absent platforms must be left alone: %+v", st)
	}
	if err := update(client.ConfigurationUpdateRequestAttributes{ConfiguredForPlatforms: []client.ConfigurationPlatform{}}); err != nil {
		t.Fatal(err)
	}
	if st := s.Configuration(created.ID); len(st.Platforms) != 0 {
		t.Fatalf("empty platforms must clear them: %v", st.Platforms)
	}

	s.ReformatConfigurationProfiles()
	if err := update(client.ConfigurationUpdateRequestAttributes{CustomSettingsValues: &client.CustomSettingsValues{ConfigurationProfile: fakeProfile}}); err != nil {
		t.Fatal(err)
	}
	st := s.Configuration(created.ID)
	if st.Profile == fakeProfile || strings.Index(st.Profile, "PayloadDisplayName") > strings.Index(st.Profile, "PayloadVersion") || !strings.Contains(st.Profile, "\n  <dict>") {
		t.Fatalf("profile not reformatted (sorted keys, two-space indent):\n%s", st.Profile)
	}
	if st.Filename != "cfg.mobileconfig" {
		t.Fatalf("filename = %q, want it kept", st.Filename)
	}

	if err := c.DeleteConfiguration(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetConfiguration(ctx, created.ID, nil); !client.IsNotFound(err) {
		t.Fatalf("GET after delete: %v, want 404", err)
	}
	if !s.Configuration(created.ID).Deleted {
		t.Fatal("configuration not marked deleted")
	}
}

func TestFakeWebhookLifecycle(t *testing.T) {
	ctx := context.Background()
	s := fakeapple.New(t)
	c := newClient(t, s)

	create := func(attrs client.WebhookCreateRequestAttributes) (*client.Webhook, error) {
		return c.CreateWebhook(ctx, client.WebhookCreateRequest{Data: client.WebhookCreateRequestData{Type: "webhooks", Attributes: attrs}})
	}
	if _, err := create(client.WebhookCreateRequestAttributes{Name: "h", EventTypes: []string{"ORG_DEVICE_ATTRIBUTE_CHANGED"}, URL: "https://example.com/h"}); err == nil || apiError(t, err).Code != "ENTITY_ERROR.ATTRIBUTE.INVALID" {
		t.Fatalf("empty secret: err = %v, want ENTITY_ERROR.ATTRIBUTE.INVALID", err)
	}
	if _, err := create(client.WebhookCreateRequestAttributes{Name: "h", EventTypes: []string{"NOPE"}, Secret: "s", URL: "https://example.com/h"}); err == nil || apiError(t, err).Code != "ENTITY_ERROR.ATTRIBUTE.INVALID" {
		t.Fatalf("bad event type: err = %v, want ENTITY_ERROR.ATTRIBUTE.INVALID", err)
	}

	created, err := create(client.WebhookCreateRequestAttributes{
		Name: "h", Enabled: false, EventTypes: []string{"ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED", "ORG_DEVICE_ATTRIBUTE_CHANGED"}, Secret: "s1", URL: "https://example.com/h",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ORG_DEVICE_ATTRIBUTE_CHANGED", "ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED"}; !slices.Equal(created.Attributes.EventTypes, want) || created.Attributes.Enabled {
		t.Fatalf("created %+v, want event types sorted and disabled", created.Attributes)
	}
	token := bearer(t, s)
	status, body := rawGet(t, s, token, "/v1/webhooks/"+created.ID)
	if status != http.StatusOK || strings.Contains(string(body), "s1") || strings.Contains(string(body), "secret") {
		t.Fatalf("GET %d must not return the secret: %s", status, body)
	}

	secret := "s2"
	if _, err := c.UpdateWebhook(ctx, client.WebhookUpdateRequest{Data: client.WebhookUpdateRequestData{Type: "webhooks", ID: created.ID, Attributes: client.WebhookUpdateRequestAttributes{Secret: &secret}}}); err != nil {
		t.Fatal(err)
	}
	if st := s.Webhook(created.ID); st.Secret != "s2" || st.SecretUpdates != 1 || st.Name != "h" {
		t.Fatalf("after secret update: %+v", st)
	}

	if err := c.DeleteWebhook(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetWebhook(ctx, created.ID); !client.IsNotFound(err) {
		t.Fatalf("GET after delete: %v, want 404", err)
	}
	if !s.Webhook(created.ID).Deleted {
		t.Fatal("webhook not marked deleted")
	}
}

func TestFakeWebhookPingAndRedelivery(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()
	hook := s.AddWebhook("hook", "https://example.com/hook", "ORG_DEVICE_ATTRIBUTE_CHANGED")
	failed := s.AddWebhookDelivery(hook, fakeapple.WebhookDeliverySeed{
		CreatedDateTime: "2026-11-10T08:00:00Z", DeliveryState: "FAILED", ErrorMessage: "connection refused",
		EventType: "ORG_DEVICE_ATTRIBUTE_CHANGED", EventPayload: `{"serialNumber":"A"}`,
	})

	pingID, err := c.CreateWebhookPing(ctx, hook)
	if err != nil || pingID == "" {
		t.Fatalf("ping: id %q, err %v", pingID, err)
	}
	if got := s.WebhookPings(hook); got != 1 {
		t.Errorf("expected one ping, got %d", got)
	}
	if _, err := c.CreateWebhookPing(ctx, "missing"); apiError(t, err).Code != "ENTITY_ERROR.RELATIONSHIP.INVALID" {
		t.Errorf("unknown webhook: expected ENTITY_ERROR.RELATIONSHIP.INVALID, got %v", err)
	}

	d, err := c.CreateWebhookRedelivery(ctx, failed)
	if err != nil {
		t.Fatalf("redelivery: %v", err)
	}
	if d.ID == failed || d.Attributes.DeliveryState != "SUCCEEDED" || !d.Attributes.Redelivery || d.Attributes.Response.HTTPStatusCode != 200 || d.Attributes.Request.URL != "https://example.com/hook" {
		t.Errorf("unexpected redelivery: %#v", d)
	}

	s.SetRedeliveryOutcome(fakeapple.RedeliveryOutcome{DeliveryState: "PENDING"})
	pending, err := c.CreateWebhookRedelivery(ctx, failed)
	if err != nil || pending.Attributes.DeliveryState != "PENDING" || pending.Attributes.SentDateTime != "" {
		t.Errorf("pending redelivery: %#v, %v", pending, err)
	}
	if got := s.Redeliveries(); len(got) != 2 || got[0] != failed || got[1] != failed {
		t.Errorf("expected two redeliveries of %s, got %v", failed, got)
	}

	deliveries, err := c.GetWebhookDeliveries(ctx, hook, url.Values{"include": {"event"}})
	if err != nil || len(deliveries) != 3 {
		t.Fatalf("expected the original and two redeliveries, got %d, %v", len(deliveries), err)
	}
	if deliveries[1].Relationships.Event.Data.ID != deliveries[0].Relationships.Event.Data.ID || deliveries[1].Event == nil || deliveries[1].Event.Attributes.Payload != `{"serialNumber":"A"}` {
		t.Errorf("redelivery should resend the template's event: %#v", deliveries[1])
	}

	if _, err := c.CreateWebhookRedelivery(ctx, "missing"); apiError(t, err).Code != "ENTITY_ERROR.RELATIONSHIP.INVALID" {
		t.Errorf("unknown delivery: expected ENTITY_ERROR.RELATIONSHIP.INVALID, got %v", err)
	}
}

func TestFakeMdmCommandExecution(t *testing.T) {
	s := fakeapple.New(t)
	c := newClient(t, s)
	ctx := context.Background()
	s.AddMdmDevice(fakeapple.MdmDevice{SerialNumber: "A1", ProductFamily: "PRODUCT_FAMILY_IPHONE"})
	s.AddMdmDevice(fakeapple.MdmDevice{SerialNumber: "B2", ProductFamily: "PRODUCT_FAMILY_IPHONE"})
	s.SetCommandOutcome("B2", "Error", fakeapple.CommandError{Description: "The device is not supervised.", Code: 12064, Domain: "MCMDMErrorDomain"})

	created, err := c.CreateMdmCommandExecution(ctx, client.MdmCommandExecutionRequest{
		CommandType: client.MdmCommandEnableLostMode, Channel: "DEVICE", SerialNumbers: []string{"A1", "B2", "NOTMANAGED"},
		Params: map[string]any{"message": "Lost", "footnote": "Reward"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	a := created.Attributes
	if a.CommandType != client.MdmCommandEnableLostMode || a.Channel != "DEVICE" || a.DevicesAccepted == nil || *a.DevicesAccepted != 2 || a.DevicesRejected == nil || *a.DevicesRejected != 1 || a.StatusSummary != nil || a.PerDeviceStatus != nil {
		t.Fatalf("a device that is not on Apple's built-in management is rejected; unexpected create response: %#v", a)
	}
	got := s.CommandExecutions()
	if len(got) != 1 || got[0].ID != created.ID || got[0].CommandType != "ENABLE_LOST_MODE" || !slices.Equal(got[0].SerialNumbers, []string{"A1", "B2", "NOTMANAGED"}) || got[0].Params["message"] != "Lost" || got[0].Params["footnote"] != "Reward" {
		t.Errorf("unexpected recorded executions: %#v", got)
	}

	first, err := c.GetMdmCommandExecution(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Attributes.PerDeviceStatus) != 2 || first.Attributes.PerDeviceStatus[0].Status != "Pending" || first.Attributes.PerDeviceStatus[1].Status != "Pending" || first.Attributes.StatusSummary.Pending != 2 {
		t.Errorf("expected both accepted devices pending on the first poll: %#v", first.Attributes)
	}
	second, err := c.GetMdmCommandExecution(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	devices := second.Attributes.PerDeviceStatus
	if len(devices) != 2 || devices[0].Status != "Acknowledged" || devices[0].RespondedAtDateTime == "" || devices[1].Status != "Error" || len(devices[1].ErrorChain) != 1 || devices[1].ErrorChain[0].ErrorCode != 12064 {
		t.Errorf("expected A1 acknowledged and B2 failed on the second poll: %#v", devices)
	}

	s.SetCommandOutcome("A1", "Pending")
	stuck, err := c.CreateMdmCommandExecution(ctx, client.MdmCommandExecutionRequest{CommandType: client.MdmCommandPlayLostModeSound, Channel: "DEVICE", SerialNumbers: []string{"A1"}})
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		e, err := c.GetMdmCommandExecution(ctx, stuck.ID)
		if err != nil || e.Attributes.PerDeviceStatus[0].Status != "Pending" {
			t.Fatalf("a device set to Pending never answers: %#v, %v", e, err)
		}
	}

	for _, tc := range []struct {
		name string
		req  client.MdmCommandExecutionRequest
		code string
	}{
		{"lost mode without message or phone", client.MdmCommandExecutionRequest{CommandType: client.MdmCommandEnableLostMode, Channel: "DEVICE", SerialNumbers: []string{"A1"}, Params: map[string]any{"footnote": "x"}}, "ENTITY_ERROR.ATTRIBUTE.REQUIRED"},
		{"parameter for another command", client.MdmCommandExecutionRequest{CommandType: client.MdmCommandEraseDevice, Channel: "DEVICE", SerialNumbers: []string{"A1"}, Params: map[string]any{"message": "x"}}, "ENTITY_ERROR.ATTRIBUTE.INVALID"},
		{"unknown command type", client.MdmCommandExecutionRequest{CommandType: "REBOOT", Channel: "DEVICE", SerialNumbers: []string{"A1"}}, "ENTITY_ERROR.ATTRIBUTE.INVALID"},
		{"undocumented channel", client.MdmCommandExecutionRequest{CommandType: client.MdmCommandPlayLostModeSound, Channel: "USER", SerialNumbers: []string{"A1"}}, "ENTITY_ERROR.ATTRIBUTE.INVALID"},
		{"missing channel", client.MdmCommandExecutionRequest{CommandType: client.MdmCommandPlayLostModeSound, SerialNumbers: []string{"A1"}}, "ENTITY_ERROR.ATTRIBUTE.REQUIRED"},
	} {
		if _, err := c.CreateMdmCommandExecution(ctx, tc.req); apiError(t, err).Code != tc.code {
			t.Errorf("%s: expected %s, got %v", tc.name, tc.code, err)
		}
	}

	targets := make([]string, 101)
	for i := range targets {
		targets[i] = `{"serialNumber":"A1"}`
	}
	req, _ := http.NewRequest(http.MethodPost, s.URL+"/v1/mdmCommandExecutions", strings.NewReader(`{"data":{"type":"mdmCommandExecutions","attributes":{"commandType":"PLAY_LOST_MODE_SOUND","channel":"DEVICE","targets":[`+strings.Join(targets, ",")+`]}}}`))
	req.Header.Set("Authorization", "Bearer "+bearer(t, s))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "ENTITY_ERROR.ATTRIBUTE.INVALID") {
		t.Errorf("101 targets: expected 409 ENTITY_ERROR.ATTRIBUTE.INVALID, got %d %s", resp.StatusCode, body)
	}
}
