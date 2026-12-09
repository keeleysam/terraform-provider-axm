// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package acctest

import (
	"errors"
	"testing"
)

func TestFindTerraform(t *testing.T) {
	t.Setenv("TF_ACC_TERRAFORM_PATH", "")
	t.Setenv("PATH", "")

	t.Setenv("CI", "")
	if _, err := findTerraform(); !errors.Is(err, errNoTerraform) {
		t.Errorf("without CI, a missing terraform should be errNoTerraform (skip), got %v", err)
	}

	t.Setenv("CI", "true")
	if _, err := findTerraform(); err == nil || errors.Is(err, errNoTerraform) {
		t.Errorf("with CI set, a missing terraform should be an error that fails the test, got %v", err)
	}

	t.Setenv("TF_ACC_TERRAFORM_PATH", "/opt/terraform")
	if tf, err := findTerraform(); err != nil || tf != "/opt/terraform" {
		t.Errorf("TF_ACC_TERRAFORM_PATH should win, got %q, %v", tf, err)
	}
}
