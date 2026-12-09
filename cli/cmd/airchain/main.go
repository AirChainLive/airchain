// Package main is the entry point for the airchain CLI.
//
// Commands: validate, inspect, search, pull, login, publish, license,
// preview. The wire contract for the registry-aware
// commands is documented in docs/spec/registry-api.md.
package main

import (
	"os"

	"github.com/AirChainLive/airchain/cli/internal/cli"
)

// version is overridden at link time via -ldflags "-X main.version=...".
// Default is "dev" so go run / go install builds stay clearly marked.
var version = "dev"

func main() {
	// cli.Report prints the error and routes the exit code, so callers
	// can distinguish "validation failed" (1) from "not implemented"
	// (2) from other failures.
	if code := cli.Report(cli.Execute(version), os.Stderr); code != 0 {
		os.Exit(code)
	}
}
