// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package acctest

import (
	"context"
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/go-plugin"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6/tf6server"

	"github.com/neilmartin83/terraform-provider-axm/internal/provider"
)

const providerAddress = "registry.terraform.io/neilmartin83/axm"

type reattachConfig struct {
	Protocol        string
	ProtocolVersion int
	Pid             int
	Test            bool
	Addr            struct{ Network, String string }
}

/*
InvokeAction runs `terraform init` and then `terraform apply -auto-approve -invoke=<address>` on config (HCL without a terraform block) in a temporary directory, against a provider served in this test process, and returns Terraform's combined output and the apply's error. terraform-plugin-testing has no step type for -invoke, so this drives the Terraform CLI directly; combine it with UseFake. The Terraform binary is TF_ACC_TERRAFORM_PATH or terraform on PATH (1.14 or later); the test is skipped when there is none.

Use resource.UnitTest with an action_trigger (see internal/actions) for anything that needs plan or state checks; use InvokeAction to cover the -invoke path itself.
*/
func InvokeAction(t *testing.T, config, address string) (string, error) {
	t.Helper()
	tf := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if tf == "" {
		var err error
		if tf, err = exec.LookPath("terraform"); err != nil {
			t.Skip("terraform is not on PATH and TF_ACC_TERRAFORM_PATH is unset")
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	reattachCh := make(chan *plugin.ReattachConfig)
	closeCh := make(chan struct{})
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- tf6server.Serve(providerAddress, providerserver.NewProtocol6(provider.New("test")()),
			tf6server.WithDebug(ctx, reattachCh, closeCh),
			tf6server.WithGoPluginLogger(hclog.NewNullLogger()),
			tf6server.WithLoggingSink(t),
		)
	}()
	var rc *plugin.ReattachConfig
	select {
	case rc = <-reattachCh:
	case err := <-serveErr:
		cancel()
		t.Fatalf("serving the provider: %v", err)
	case <-time.After(30 * time.Second):
		cancel()
		t.Fatal("timed out waiting for the provider to start")
	}
	t.Cleanup(func() {
		cancel()
		<-closeCh
	})

	reattach := reattachConfig{Protocol: string(rc.Protocol), ProtocolVersion: rc.ProtocolVersion, Pid: rc.Pid, Test: true}
	reattach.Addr.Network, reattach.Addr.String = rc.Addr.Network(), rc.Addr.String()
	reattachJSON, err := json.Marshal(map[string]reattachConfig{providerAddress: reattach})
	if err != nil {
		t.Fatalf("encoding TF_REATTACH_PROVIDERS: %v", err)
	}

	dir := t.TempDir()
	versions := "terraform {\n  required_providers {\n    axm = {\n      source = \"neilmartin83/axm\"\n    }\n  }\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(versions+config), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, tf, append([]string{"-chdir=" + dir}, args...)...)
		cmd.Env = append(os.Environ(), "TF_REATTACH_PROVIDERS="+string(reattachJSON), "TF_IN_AUTOMATION=1", "CHECKPOINT_DISABLE=1")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run("init", "-no-color", "-input=false"); err != nil {
		t.Fatalf("terraform init: %v\n%s", err, out)
	}
	return run("apply", "-no-color", "-input=false", "-auto-approve", "-invoke="+address)
}
