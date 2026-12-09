// Package main is the entry point for the airchain CLI.
//
// Commands: validate, inspect, search, pull, login, publish, license,
// preview. The wire contract for the registry-aware
// commands is documented in docs/spec/registry-api.md.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/AirChainLive/airchain/cli/internal/cli"
)

// version is overridden at link time via -ldflags "-X main.version=...".
// Default is "dev" so go run / go install builds stay clearly marked.
var version = "dev"

func main() {
	if err := cli.Execute(version); err != nil {
		// Cobra already printed the error in most cases; keep the
		// exit code routing here so callers can distinguish
		// "validation failed" (1) from "not implemented" (2) from
		// other failures.
		var ee *cli.ExitError
		if errors.As(err, &ee) {
			os.Exit(ee.Code)
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
