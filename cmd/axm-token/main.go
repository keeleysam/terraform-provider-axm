// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

/*
Command axm-token fetches one Apple Business or School Manager API access token and prints it, so it can be handed to every provider process of a Terraform run through AXM_ACCESS_TOKEN instead of each process requesting its own:

	export AXM_ACCESS_TOKEN="$(go run ./cmd/axm-token)"

It reads AXM_CLIENT_ID, AXM_KEY_ID, AXM_PRIVATE_KEY, AXM_TEAM_ID (defaults to AXM_CLIENT_ID), AXM_SCOPE (defaults to business.api) and AXM_TOKEN_URL (optional override of Apple's token endpoint), and retries while the token endpoint rate limits the request. Only the token and a newline go to stdout; errors go to stderr with exit code 1. It writes no files and never logs the token. Tokens last one hour.

It is built with `go build ./cmd/axm-token` and is not part of the release artifacts.
*/
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
)

func main() {
	os.Exit(run(context.Background(), os.Getenv, os.Stdout, os.Stderr))
}

// run fetches a token with the credentials getenv returns, prints it to stdout and returns the exit code.
func run(ctx context.Context, getenv func(string) string, stdout, stderr io.Writer) int {
	opts := client.ClientOptions{
		TokenURL:   getenv("AXM_TOKEN_URL"),
		TeamID:     getenv("AXM_TEAM_ID"),
		ClientID:   getenv("AXM_CLIENT_ID"),
		KeyID:      getenv("AXM_KEY_ID"),
		PrivateKey: getenv("AXM_PRIVATE_KEY"),
		Scope:      getenv("AXM_SCOPE"),
	}
	if opts.TeamID == "" {
		opts.TeamID = opts.ClientID
	}
	if opts.Scope == "" {
		opts.Scope = "business.api"
	}

	var missing []string
	for _, v := range []struct{ name, value string }{{"AXM_CLIENT_ID", opts.ClientID}, {"AXM_KEY_ID", opts.KeyID}, {"AXM_PRIVATE_KEY", opts.PrivateKey}} {
		if v.value == "" {
			missing = append(missing, v.name)
		}
	}
	if len(missing) > 0 {
		return fail(stderr, fmt.Errorf("missing environment variables: %s", strings.Join(missing, ", ")))
	}

	token, err := client.FetchAccessToken(ctx, opts)
	if err != nil {
		return fail(stderr, err)
	}
	if token == "" {
		return fail(stderr, errors.New("the token endpoint returned an empty access token"))
	}
	if _, err := fmt.Fprintln(stdout, token); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func fail(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "axm-token: %v\n", err)
	return 1
}
