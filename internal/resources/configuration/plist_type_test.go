// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package configuration

import (
	"context"
	"testing"
)

func TestPlistEqual(t *testing.T) {
	const compact = `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>B</key><integer>1</integer><key>A</key><array><string>x</string><true/></array></dict></plist>`
	const reformatted = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
  <dict>
    <key>A</key>
    <array>
      <string>x</string>
      <true/>
    </array>
    <key>B</key>
    <integer>1</integer>
  </dict>
</plist>
`
	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{"identical", compact, compact, true},
		{"whitespace, key order and doctype", compact, reformatted, true},
		{"different value", compact, `<plist version="1.0"><dict><key>B</key><integer>2</integer><key>A</key><array><string>x</string><true/></array></dict></plist>`, false},
		{"integer is not real", `<plist version="1.0"><integer>1</integer></plist>`, `<plist version="1.0"><real>1</real></plist>`, false},
		{"array order matters", `<plist version="1.0"><array><string>a</string><string>b</string></array></plist>`, `<plist version="1.0"><array><string>b</string><string>a</string></array></plist>`, false},
		{"data with different base64 wrapping", `<plist version="1.0"><data>SGVsbG8sIHdvcmxkIQ==</data></plist>`, "<plist version=\"1.0\"><data>\n\tSGVsbG8s\n\tIHdvcmxk\n\tIQ==\n</data></plist>", true},
		{"different data", `<plist version="1.0"><data>SGVsbG8sIHdvcmxkIQ==</data></plist>`, `<plist version="1.0"><data>SGVsbG8sIHdvcmxkPw==</data></plist>`, false},
		{"same date", `<plist version="1.0"><date>2026-12-09T10:00:00Z</date></plist>`, "<plist version=\"1.0\">\n  <date>2026-12-09T10:00:00Z</date>\n</plist>", true},
		{"different date", `<plist version="1.0"><date>2026-12-09T10:00:00Z</date></plist>`, `<plist version="1.0"><date>2026-12-09T10:00:01Z</date></plist>`, false},
		{"text property lists are not decoded", `abc`, `abc `, false},
		{"not a property list on one side", compact, "not xml <", false},
		{"identical non property lists", "not xml <", "not xml <", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := plistEqual(tt.a, tt.b); got != tt.want {
				t.Errorf("plistEqual = %v, want %v", got, tt.want)
			}
			eq, diags := newPlistValue(tt.a).StringSemanticEquals(context.Background(), newPlistValue(tt.b))
			if diags.HasError() || eq != tt.want {
				t.Errorf("StringSemanticEquals = %v (%v), want %v", eq, diags, tt.want)
			}
		})
	}
}
