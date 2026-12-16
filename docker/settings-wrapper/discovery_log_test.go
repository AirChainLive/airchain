// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

// nvnmosdLine is a line as nvnmosd writes it, with its colours.
func nvnmosdLine(second, level, message, categories string) string {
	return "\x1b[2m2026-12-16T23:07:" + second + ".808573Z\x1b[0m \x1b[31m" + level + "\x1b[0m " +
		"\x1b[2mlibnvnmos\x1b[0m\x1b[2m:\x1b[0m " + message +
		" \x1b[3mlibnvnmos_level\x1b[0m\x1b[2m=\x1b[0m20 \x1b[3mcategories\x1b[0m\x1b[2m=\x1b[0m\"" + categories + "\"\n"
}

// failedSearch is what nmos-cpp logs for one search for each API without an
// Avahi daemon.
func failedSearch(second string) string {
	return nvnmosdLine(second, " INFO", "Attempting discovery of a Registration API in domain: local.", "node_behaviour") +
		nvnmosdLine(second, " INFO", "Attempting discovery of a System API in domain: local.", "node_system_behaviour") +
		nvnmosdLine(second, "ERROR", "DNSServiceBrowse reported error: -65537", "node_behaviour") +
		nvnmosdLine(second, " WARN", "Did not discover a suitable Registration API via DNS-SD", "node_behaviour") +
		nvnmosdLine(second, " WARN", "Did not discover a suitable System API via DNS-SD", "node_system_behaviour")
}

const leftOut = "[w] the search for NMOS services by DNS-SD goes on, and its repeated messages are left out; " +
	"the node's NMOS APIs work without a registry\n"

func newDiscoveryLog() (*discoveryLog, *bytes.Buffer) {
	out := &bytes.Buffer{}
	return &discoveryLog{out: out, logger: log.New(out, "[w] ", 0)}, out
}

func TestDiscoveryLog(t *testing.T) {
	registerError := nvnmosdLine("21", "ERROR", "DNSServiceRegister reported error: -65537 while registering advertisement for: node", "node_behaviour")
	browseError := nvnmosdLine("21", "ERROR", "DNSServiceBrowse reported error: -65537", "node_behaviour")
	otherCode := nvnmosdLine("23", "ERROR", "DNSServiceBrowse reported error: -65563", "node_behaviour")
	found := nvnmosdLine("24", " INFO", "Discovered 1 Registration API(s)", "node_behaviour")
	resolveError := nvnmosdLine("25", "ERROR", "DNSServiceResolve reported error: -65537", "node_behaviour")
	quoted := nvnmosdLine("25", "ERROR", "Bad label: DNSServiceBrowse reported error: -65537", "")

	for _, test := range []struct{ name, in, want string }{
		{"one failed search is written whole", failedSearch("21"), failedSearch("21")},
		{"its repeats are left out, and the log says so once",
			failedSearch("21") + failedSearch("22") + failedSearch("23"),
			failedSearch("21") + leftOut},
		{"an error repeated within one search is left out without a word",
			browseError + browseError, browseError},
		{"another error code is written",
			failedSearch("21") + failedSearch("22") + otherCode,
			failedSearch("21") + leftOut + otherCode},
		{"a failure after an API was found is written again",
			failedSearch("21") + failedSearch("22") + found + failedSearch("25") + failedSearch("26"),
			failedSearch("21") + leftOut + found + failedSearch("25") + leftOut},
		{"every other line is written each time",
			strings.Repeat(registerError+resolveError+quoted+"\nplain text\n", 3),
			strings.Repeat(registerError+resolveError+quoted+"\nplain text\n", 3)},
	} {
		t.Run(test.name, func(t *testing.T) {
			// Whatever the pieces the output arrives in, the result is the same.
			for _, size := range []int{1, 7, 100, len(test.in)} {
				filter, out := newDiscoveryLog()
				for rest := []byte(test.in); len(rest) > 0; {
					piece := rest[:min(size, len(rest))]
					if n, err := filter.Write(piece); n != len(piece) || err != nil {
						t.Fatalf("Write = %d, %v, want %d", n, err, len(piece))
					}
					rest = rest[len(piece):]
				}
				if out.String() != test.want {
					t.Errorf("in pieces of %d bytes:\n%s\nwant\n%s", size, out, test.want)
				}
			}
		})
	}
}

// What a process writes passes through the filter it is started with, up to
// an end without a line end.
func TestSpawnFiltersTheOutput(t *testing.T) {
	filter, out := newDiscoveryLog()
	in := failedSearch("21") + failedSearch("22") + "the end"
	p, err := spawn([]string{"/bin/sh", "-c", `printf '%s' "$OUTPUT"`}, []string{"OUTPUT=" + in}, filter)
	if err != nil {
		t.Fatal(err)
	}
	<-p.done
	if want := failedSearch("21") + leftOut + "the end"; p.status != 0 || out.String() != want {
		t.Errorf("status %d, output\n%s\nwant\n%s", p.status, out, want)
	}
}
