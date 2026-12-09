// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6/tf6server"
	"github.com/neilmartin83/terraform-provider-axm/internal/provider"
)

var (
	version string = "dev"
)

// main serves the provider through tf6server rather than providerserver.Serve, so the server can carry provider.NewProtocol6's workaround for write-only action attributes.
func main() {
	var debug bool

	flag.BoolVar(&debug, "debug", false, "set to true to run the provider with support for debuggers like delve")
	flag.Parse()

	var opts []tf6server.ServeOpt
	if debug {
		opts = append(opts, tf6server.WithManagedDebug())
	}

	err := tf6server.Serve("registry.terraform.io/neilmartin83/axm", provider.NewProtocol6(version), opts...)

	if err != nil {
		log.Fatal(err.Error())
	}
}
