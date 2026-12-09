// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

func fakeClient(t *testing.T, s *fakeapple.Server) *client.Client {
	t.Helper()
	c, err := client.New(client.ClientOptions{
		BaseURL:           s.URL,
		TokenURL:          s.TokenURL,
		TeamID:            "BUSINESSAPI.fake-client",
		ClientID:          "BUSINESSAPI.fake-client",
		KeyID:             "fake-key",
		Scope:             "business.api",
		PrivateKey:        fakeapple.PrivateKeyPEM(t),
		RequestsPerSecond: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestFamilyConflict(t *testing.T) {
	s := fakeapple.New(t)
	r := &MdmServerResource{client: fakeClient(t, s)}
	holder := s.AddMdmServer("Holder", "APPLE_TV")
	ctx := context.Background()
	conflict := func(detail string) error {
		return &client.APIError{StatusCode: http.StatusConflict, Code: "STATE_ERROR", Title: "The request cannot be fulfilled because of the state of another resource.", Detail: detail}
	}

	cases := map[string]struct {
		err       error
		requested []client.MdmServerProductFamily
		want      string
		ok        bool
	}{
		"holder looked up": {
			err:       conflict("FAILED_PRECONDITION: Product family AppleTV is already assigned to server " + holder),
			requested: []client.MdmServerProductFamily{"MAC", "APPLE_TV"},
			want:      "Device type APPLE_TV is already the default on MDM server Holder (" + holder + "). Remove it from that server's default_product_families first, then apply again.",
			ok:        true,
		},
		"holder lookup fails, family from Apple's spelling": {
			err:       conflict("FAILED_PRECONDITION: Product family AppleTV is already assigned to server DEADBEEF"),
			requested: []client.MdmServerProductFamily{"MAC", "APPLE_TV"},
			want:      "Device type APPLE_TV is already the default on MDM server DEADBEEF. Remove it from that server's default_product_families first, then apply again.",
			ok:        true,
		},
		"holder lookup and Apple's spelling both fail, one requested": {
			err:       conflict("FAILED_PRECONDITION: already assigned to server DEADBEEF"),
			requested: []client.MdmServerProductFamily{"MAC"},
			want:      "Device type MAC is already the default on MDM server DEADBEEF. Remove it from that server's default_product_families first, then apply again.",
			ok:        true,
		},
		"holder lookup and Apple's spelling both fail, several requested": {
			err:       conflict("FAILED_PRECONDITION: already assigned to server DEADBEEF"),
			requested: []client.MdmServerProductFamily{"MAC", "IPAD", "IPHONE"},
			want:      "Device type IPAD, IPHONE or MAC is already the default on MDM server DEADBEEF. Remove it from that server's default_product_families first, then apply again.",
			ok:        true,
		},
		"other state error": {
			err:       conflict("FAILED_PRECONDITION: something else"),
			requested: []client.MdmServerProductFamily{"MAC"},
		},
		"entity error": {
			err:       &client.APIError{StatusCode: http.StatusConflict, Code: "ENTITY_ERROR.ATTRIBUTE.INVALID", Detail: "already assigned to server " + holder},
			requested: []client.MdmServerProductFamily{"MAC"},
		},
		"no families requested": {
			err: conflict("FAILED_PRECONDITION: Product family AppleTV is already assigned to server " + holder),
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := r.familyConflict(ctx, tc.err, tc.requested)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("familyConflict = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestAddCreateFamiliesWarning(t *testing.T) {
	s := fakeapple.New(t)
	r := &MdmServerResource{client: fakeClient(t, s)}
	holder := s.AddMdmServer("Holder", "IPAD")
	ctx := context.Background()

	var diags diag.Diagnostics
	conflict := &client.APIError{StatusCode: http.StatusConflict, Code: "STATE_ERROR", Detail: "FAILED_PRECONDITION: Product family iPad is already assigned to server " + holder}
	r.addCreateFamiliesWarning(ctx, &diags, conflict, []client.MdmServerProductFamily{"IPAD"})
	if diags.HasError() || diags.WarningsCount() != 1 {
		t.Fatalf("diagnostics = %v, want one warning and no error", diags)
	}
	want := "Device type IPAD is already the default on MDM server Holder (" + holder + "). Remove it from that server's default_product_families first, then apply again. The MDM server was created and is kept"
	if got := diags[0].Detail(); !strings.HasPrefix(got, want) {
		t.Errorf("warning detail = %q, want it to start with %q", got, want)
	}

	diags = nil
	r.addCreateFamiliesWarning(ctx, &diags, errors.New("connection reset"), []client.MdmServerProductFamily{"MAC"})
	if diags.HasError() || diags.WarningsCount() != 1 || !strings.Contains(diags[0].Detail(), "connection reset") {
		t.Fatalf("diagnostics = %v, want one warning carrying the error", diags)
	}
}

func TestParseServerCertificate(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "parse"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	pemText := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	b64pem := base64.StdEncoding.EncodeToString([]byte(pemText))

	fromPEM, err := parseServerCertificate(pemText)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := b64pem[:20] + "\n" + b64pem[20:] + "\n"
	fromB64, err := parseServerCertificate(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	if fromPEM != fromB64 {
		t.Fatalf("PEM and line-wrapped base64 of the PEM differ: %+v vs %+v", fromPEM, fromB64)
	}
	fromDER, err := parseServerCertificate(base64.StdEncoding.EncodeToString(der))
	if err != nil {
		t.Fatal(err)
	}
	if fromDER.sha256 != fromPEM.sha256 || fromDER.data != base64.StdEncoding.EncodeToString(der) {
		t.Fatalf("DER input: %+v", fromDER)
	}

	padded, err := parseServerCertificate("\n  \t" + pemText + "\n\n  ")
	if err != nil {
		t.Fatalf("single certificate with surrounding whitespace: %v", err)
	}
	if padded != fromPEM {
		t.Fatalf("surrounding whitespace changed what is sent: %+v vs %+v", padded, fromPEM)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	bundle := pemText + keyPEM
	for name, input := range map[string]string{
		"not base64":                  "not a certificate",
		"private key only":            keyPEM,
		"base64 garbage":              base64.StdEncoding.EncodeToString([]byte("garbage")),
		"certificate and key as PEM":  bundle,
		"certificate and key base64":  base64.StdEncoding.EncodeToString([]byte(bundle)),
		"key then certificate":        keyPEM + pemText,
		"two certificates":            pemText + pemText,
		"two certificates base64":     base64.StdEncoding.EncodeToString([]byte(pemText + pemText)),
		"text before the certificate": "subject=CN=parse\n" + pemText,
		"DER with trailing bytes":     base64.StdEncoding.EncodeToString(append(slices.Clone(der), keyDER...)),
	} {
		if _, err := parseServerCertificate(input); err == nil || !strings.Contains(err.Error(), "server_certificate_wo") {
			t.Errorf("%s: err = %v, want an error naming server_certificate_wo", name, err)
		}
	}
}
