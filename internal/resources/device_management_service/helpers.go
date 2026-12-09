// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package device_management_service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// extractStrings converts a types.Set containing string values into a slice of strings,
// handling null and unknown values appropriately.
func extractStrings(set types.Set) []string {
	var result []string
	if set.IsNull() || set.IsUnknown() {
		return result
	}
	for _, v := range set.Elements() {
		if strVal, ok := v.(types.String); ok && !strVal.IsUnknown() && !strVal.IsNull() {
			result = append(result, strVal.ValueString())
		}
	}
	return result
}

// stringsToSet converts a slice of strings into a types.Set of string values.
func stringsToSet(values []string) (types.Set, diag.Diagnostics) {
	elements := make([]attr.Value, len(values))
	for i, value := range values {
		elements[i] = types.StringValue(value)
	}

	return types.SetValue(types.StringType, elements)
}

// downloadAndParseActivityLog downloads the CSV from a pre-signed URL and parses it into a summary.
// This is a standalone function (not a client method) because the URL is pre-signed and doesn't
// require authentication - it's a utility operation, not an API call.
func downloadAndParseActivityLog(ctx context.Context, downloadURL string) (string, error) {
	if downloadURL == "" {
		return "", fmt.Errorf("no download URL provided")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to download activity log: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to download activity log: HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read activity log: %w", err)
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return "", fmt.Errorf("failed to parse CSV: %w", err)
	}

	var summary strings.Builder
	var inDataSection bool
	var headers []string
	var errorCount int
	var errors []map[string]string

	for _, record := range records {
		if len(record) == 0 {
			continue
		}

		allEmpty := true
		for _, field := range record {
			if strings.TrimSpace(field) != "" {
				allEmpty = false
				break
			}
		}
		if allEmpty {
			continue
		}

		if !inDataSection && len(record) > 0 && strings.Contains(strings.ToLower(record[0]), "serial_number") {
			inDataSection = true
			headers = record
			continue
		}

		if inDataSection && len(headers) > 0 {
			rowData := make(map[string]string)
			for i, header := range headers {
				if i < len(record) {
					rowData[strings.TrimSpace(header)] = strings.TrimSpace(record[i])
				}
			}

			status := rowData["operation_status"]
			if status != "" && status != "SUCCESS" {
				errorCount++
				errors = append(errors, rowData)
			}
		}
	}

	if errorCount == 0 {
		summary.WriteString("Activity completed but detailed results are available in the activity log.")
	} else {
		fmt.Fprintf(&summary, "Activity completed with %d error(s):\n\n", errorCount)

		for i, errRow := range errors {
			if i >= 10 {
				fmt.Fprintf(&summary, "... and %d more error(s). Check Apple Business Manager console for full details.\n", errorCount-10)
				break
			}

			serial := errRow["serial_number"]
			status := errRow["operation_status"]
			subStatus := errRow["operation_substatus"]

			fmt.Fprintf(&summary, "  • Serial: %s - Status: %s", serial, status)
			if subStatus != "" {
				fmt.Fprintf(&summary, " (%s)", subStatus)
			}
			summary.WriteString("\n")
		}
	}

	return summary.String(), nil
}
