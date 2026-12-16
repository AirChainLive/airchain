// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"log"
	"regexp"
	"strings"
)

// discoveryLog passes the output of nvnmosd on, line by line, without the
// repeats of a search for an NMOS registry that keeps failing.
//
// nmos-cpp searches for a Registration API and a System API by DNS-SD. While
// it finds none it searches again every second, with no back-off, and logs
// the same errors and warnings each time. An image runs no Avahi daemon, so
// there every search fails. discoveryLog writes each of those messages once,
// and says so when the search is repeated. A message that differs, such as
// another error code, is written, and so is every other line. When a search
// finds an API, the messages of the next failure are written again.
type discoveryLog struct {
	out    io.Writer
	logger *log.Logger
	line   []byte          // the start of a line whose end has not arrived
	seen   map[string]bool // the messages of the failing search written so far
	noted  bool            // the logger has said that repeats are left out
}

// notFound starts the message nmos-cpp logs at the end of a search that
// finds nothing.
const notFound = "Did not discover a suitable "

var (
	// colour is the styling nvnmosd puts around the parts of a line.
	colour = regexp.MustCompile(`\x1b\[[0-9;]*m`)

	// searchLine matches the lines nmos-cpp logs for a search that finds
	// nothing. Its group is the message.
	searchLine = regexp.MustCompile(`^\S+ +[A-Z]+ libnvnmos: (` +
		`Attempting discovery of a (?:Registration|System) API in domain: \S+` +
		`|DNSServiceBrowse reported error: -?\d+` +
		`|` + notFound + `(?:Registration|System) API via DNS-SD` +
		`) libnvnmos_level=`)

	// foundLine matches the line nmos-cpp logs for a search that finds an API.
	foundLine = regexp.MustCompile(`^\S+ +[A-Z]+ libnvnmos: Discovered \d+ (?:Registration|System) API`)
)

func (d *discoveryLog) Write(p []byte) (int, error) {
	d.line = append(d.line, p...)
	for {
		end := bytes.IndexByte(d.line, '\n') + 1
		if end == 0 {
			return len(p), nil
		}
		line := d.line[:end]
		d.line = d.line[end:]
		if d.repeats(line) {
			continue
		}
		if _, err := d.out.Write(line); err != nil {
			return 0, err
		}
	}
}

// flush writes what is left when the output ends without a line end.
func (d *discoveryLog) flush() {
	_, _ = d.out.Write(d.line)
	d.line = nil
}

// repeats reports whether line is a message of the failing search that has
// been written before.
func (d *discoveryLog) repeats(line []byte) bool {
	plain := colour.ReplaceAll(line, nil)
	if foundLine.Match(plain) {
		d.seen, d.noted = nil, false
		return false
	}
	match := searchLine.FindSubmatch(plain)
	if match == nil {
		return false
	}
	message := string(match[1])
	if !d.seen[message] {
		if d.seen == nil {
			d.seen = map[string]bool{}
		}
		d.seen[message] = true
		return false
	}
	// One search can log the same error twice, so only a second result shows
	// that the search is repeated.
	if !d.noted && strings.HasPrefix(message, notFound) {
		d.noted = true
		d.logger.Printf("the search for NMOS services by DNS-SD goes on, and its repeated messages are left out; " +
			"the node's NMOS APIs work without a registry")
	}
	return true
}
