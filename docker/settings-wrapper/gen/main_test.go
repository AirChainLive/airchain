// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// The descriptions the images ship are the ones their manifests give.
func TestDescriptionsMatchTheirManifests(t *testing.T) {
	stale, err := generate(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range stale {
		t.Errorf("%s differs from its manifest; run `go run .` in this directory", path)
	}
}
