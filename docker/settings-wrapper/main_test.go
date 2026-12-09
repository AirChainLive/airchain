// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The test binary plays four parts. Run by `go test` it is the tests. With
// STAND_IN set it is the tool. Run with the arguments stand-in-daemon and a
// path it is the daemon. With WRAPPER_UNDER_TEST set it is the wrapper, with
// the stand-in as the tool of its one image, and the stand-in daemon as its
// daemon when STAND_IN_DAEMON names the daemon's ready file.
func TestMain(m *testing.M) {
	switch {
	case len(os.Args) == 3 && os.Args[1] == "stand-in-daemon":
		standInDaemon(os.Args[2])
	case os.Getenv("STAND_IN") != "":
		standIn()
	case os.Getenv("WRAPPER_UNDER_TEST") != "":
		record := os.Getenv("STAND_IN_RECORD")
		img := standInImage(record)
		if ready := os.Getenv("STAND_IN_DAEMON"); ready != "" {
			exe, err := os.Executable()
			if err != nil {
				os.Exit(99)
			}
			img.daemon, img.ready = []string{exe, "stand-in-daemon", ready}, ready
		}
		os.Exit(run(
			[]string{"-description", os.Getenv("WRAPPER_DESCRIPTION")},
			map[string]image{"test/stand-in": img},
			listenOnLoopback,
		))
	default:
		os.Exit(m.Run())
	}
}

// standIn is the tool the tests wrap. It writes what happens to it, one line
// each, to the file STAND_IN_RECORD names: its command line when it starts,
// and the signal that stops it. It exits with the status STAND_IN_EXIT names.
//
// STAND_IN_MODE=exit makes it exit as soon as it has started.
// STAND_IN_MODE=deaf makes it ignore its stop signal.
// STAND_IN_MODE=parent makes it start a deaf stand-in of its own first. It
// writes that process's id, and the process records to <record>.child.
func standIn() {
	record := func(line string) {
		file, err := os.OpenFile(os.Getenv("STAND_IN_RECORD"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			os.Exit(99)
		}
		fmt.Fprintln(file, line)
		file.Close()
	}
	status, _ := strconv.Atoi(os.Getenv("STAND_IN_EXIT"))
	mode := os.Getenv("STAND_IN_MODE")

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	if mode == "parent" {
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "STAND_IN_MODE=deaf", "STAND_IN_RECORD="+os.Getenv("STAND_IN_RECORD")+".child")
		if err := child.Start(); err != nil {
			os.Exit(99)
		}
		record(fmt.Sprintf("child %d", child.Process.Pid))
	}
	record(strings.TrimSpace("start " + strings.Join(os.Args[1:], " ")))
	if mode == "exit" {
		os.Exit(status)
	}
	for sig := range signals {
		record("signal " + signalName(sig.(syscall.Signal)))
		if mode != "deaf" {
			os.Exit(status)
		}
	}
}

// standInDaemon is the daemon the tests wrap. It writes what happens to it to
// the tool's record: "daemon start" once it has created its ready file, and
// "daemon signal <name>" when it is stopped. STAND_IN_DAEMON_MODE=exit makes
// it exit with status 5 soon after it is ready.
func standInDaemon(ready string) {
	record := func(line string) {
		file, err := os.OpenFile(os.Getenv("STAND_IN_RECORD"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			os.Exit(99)
		}
		fmt.Fprintln(file, line)
		file.Close()
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	if err := os.WriteFile(ready, nil, 0o644); err != nil {
		os.Exit(99)
	}
	record("daemon start")
	if os.Getenv("STAND_IN_DAEMON_MODE") == "exit" {
		time.Sleep(200 * time.Millisecond)
		os.Exit(5)
	}
	sig := <-signals
	record("daemon signal " + signalName(sig.(syscall.Signal)))
	os.Exit(0)
}

// standInImage is an image whose tool is the stand-in. Its one mapped
// setting is level, which becomes the argument level=<n>. The tool cannot do
// level 13. It stops on SIGINT.
func standInImage(record string, env ...string) image {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return image{
		stop: syscall.SIGINT,
		build: func(values map[string]any, n node) (launch, map[string]string, error) {
			if values["level"] == float64(13) {
				return launch{}, map[string]string{"level": "the tool cannot do 13"}, nil
			}
			note := filepath.Join(n.dir, "note.txt")
			return launch{
				Args:  []string{exe, fmt.Sprintf("level=%v", values["level"])},
				Env:   append([]string{"STAND_IN=1", "STAND_IN_RECORD=" + record}, env...),
				Files: map[string][]byte{note: []byte(fmt.Sprintf("level %v\n", values["level"]))},
			}, nil, nil
		},
	}
}

// standInDescription describes the settings of the stand-in's node.
func standInDescription(port int) *description {
	return &description{
		Ref:      "test/stand-in",
		Name:     "stand-in",
		Endpoint: endpoint{Port: port, Path: "/settings"},
		Config: []setting{
			{ID: "level", Type: "integer", Default: json.RawMessage("1"), Range: []float64{0, 20}},
			{ID: "mode", Type: "enum", Default: json.RawMessage(`"a"`), Values: []any{"a", "b"}},
			{ID: "note", Type: "string"},
		},
	}
}

func listenOnLoopback(port int) (net.Listener, error) {
	return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
}

// newTestSupervisor returns a supervisor over the stand-in, and the file the
// stand-in records to.
func newTestSupervisor(t *testing.T, env ...string) (*supervisor, string) {
	t.Helper()
	record := filepath.Join(t.TempDir(), "record")
	n := node{name: "stand-in", env: os.Getenv, stat: os.Stat, dir: t.TempDir()}
	sup := newSupervisor(standInImage(record, env...), n, log.New(io.Discard, "", 0))
	t.Cleanup(func() { sup.shutdown() })
	return sup, record
}

// recorded returns the lines the stand-in has written.
func recorded(t *testing.T, record string) []string {
	t.Helper()
	raw, err := os.ReadFile(record)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

// waitRecorded waits until the stand-in has written exactly the lines given.
func waitRecorded(t *testing.T, record string, want ...string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		have := recorded(t, record)
		if strings.Join(have, "\n") == strings.Join(want, "\n") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the stand-in recorded\n  %q\nwant\n  %q", have, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

// startWrapper runs the wrapper as its own process, as an image does, and
// waits until it serves its settings endpoint.
func startWrapper(t *testing.T, env ...string) (wrapper *exec.Cmd, url, record string) {
	t.Helper()
	port := freePort(t)
	dir := t.TempDir()
	record = filepath.Join(dir, "record")
	descriptionPath := filepath.Join(dir, "settings.json")
	raw, err := json.Marshal(standInDescription(port))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(descriptionPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wrapper = exec.Command(exe)
	wrapper.Env = append(os.Environ(),
		"WRAPPER_UNDER_TEST=1",
		"WRAPPER_DESCRIPTION="+descriptionPath,
		"STAND_IN_RECORD="+record,
	)
	wrapper.Env = append(wrapper.Env, env...)
	if err := wrapper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = wrapper.Process.Kill()
		_ = wrapper.Wait()
	})

	url = fmt.Sprintf("http://127.0.0.1:%d/settings", port)
	deadline := time.Now().Add(10 * time.Second)
	for {
		response, err := http.Get(url)
		if err == nil {
			response.Body.Close()
			return wrapper, url, record
		}
		if time.Now().After(deadline) {
			t.Fatalf("the wrapper does not serve %s: %v", url, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func putJSON(t *testing.T, url, body string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPut, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(bytes.TrimSpace(answer))
}

func exitCode(t *testing.T, wrapper *exec.Cmd) int {
	t.Helper()
	done := make(chan struct{})
	go func() {
		_ = wrapper.Wait()
		close(done)
	}()
	select {
	case <-done:
		return wrapper.ProcessState.ExitCode()
	case <-time.After(10 * time.Second):
		t.Fatal("the wrapper did not exit")
		return -1
	}
}

// SIGTERM to the wrapper reaches the tool as the tool's own stop signal, and
// the wrapper exits with the tool's status.
func TestWrapperStopsTheToolOnSIGTERMAndExitsWithItsStatus(t *testing.T) {
	wrapper, url, record := startWrapper(t, "STAND_IN_EXIT=7")

	if status, answer := putJSON(t, url, `{"level": 3, "mode": "a"}`); status != http.StatusOK {
		t.Fatalf("PUT answered %d %s", status, answer)
	}
	waitRecorded(t, record, "start level=3")

	if err := wrapper.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if code := exitCode(t, wrapper); code != 7 {
		t.Errorf("the wrapper exited with %d, want the tool's status 7", code)
	}
	waitRecorded(t, record, "start level=3", "signal SIGINT")
}

// A wrapper that is stopped before any settings arrive has started no tool.
func TestWrapperStoppedBeforeAnySettingsStartsNoTool(t *testing.T) {
	wrapper, _, record := startWrapper(t)

	if err := wrapper.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if code := exitCode(t, wrapper); code != 0 {
		t.Errorf("the wrapper exited with %d, want 0", code)
	}
	if lines := recorded(t, record); lines != nil {
		t.Errorf("the tool ran: %q", lines)
	}
}

// When the tool exits on its own, the wrapper exits with the tool's status.
func TestWrapperExitsWithTheToolsStatusWhenTheToolExits(t *testing.T) {
	wrapper, url, _ := startWrapper(t, "STAND_IN_MODE=exit", "STAND_IN_EXIT=3")

	if status, answer := putJSON(t, url, `{"level": 3, "mode": "a"}`); status != http.StatusOK {
		t.Fatalf("PUT answered %d %s", status, answer)
	}
	if code := exitCode(t, wrapper); code != 3 {
		t.Errorf("the wrapper exited with %d, want the tool's status 3", code)
	}
}

func TestWrapperDoesNotStartWithoutAMappingForItsNode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	description := `{"ref": "test/unknown", "name": "unknown", "settingsEndpoint": {"port": 8080}, "config": []}`
	if err := os.WriteFile(path, []byte(description), 0o644); err != nil {
		t.Fatal(err)
	}
	listen := func(int) (net.Listener, error) {
		t.Error("the wrapper served the endpoint of a node it has no mapping for")
		return listenOnLoopback(0)
	}
	if code := run([]string{"-description", path}, images, listen); code != 2 {
		t.Errorf("run returned %d, want 2", code)
	}
}

// The daemon starts before the settings endpoint is served and runs while
// the tool runs. On SIGTERM the wrapper stops the tool first, then the
// daemon.
func TestWrapperStartsTheDaemonFirstAndStopsItLast(t *testing.T) {
	ready := filepath.Join(t.TempDir(), "daemon.sock")
	wrapper, url, record := startWrapper(t, "STAND_IN_DAEMON="+ready)
	waitRecorded(t, record, "daemon start")

	if status, answer := putJSON(t, url, `{"level": 3, "mode": "a"}`); status != http.StatusOK {
		t.Fatalf("PUT answered %d %s", status, answer)
	}
	waitRecorded(t, record, "daemon start", "start level=3")
	if status, answer := putJSON(t, url, `{"level": 4, "mode": "a"}`); status != http.StatusOK {
		t.Fatalf("PUT answered %d %s", status, answer)
	}
	waitRecorded(t, record, "daemon start", "start level=3", "signal SIGINT", "start level=4")

	if err := wrapper.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if code := exitCode(t, wrapper); code != 0 {
		t.Errorf("the wrapper exited with %d, want the tool's status 0", code)
	}
	waitRecorded(t, record, "daemon start", "start level=3", "signal SIGINT", "start level=4",
		"signal SIGINT", "daemon signal SIGTERM")
}

// When the daemon exits on its own, the wrapper stops the tool and exits
// with status 2.
func TestWrapperExitsWhenTheDaemonExits(t *testing.T) {
	ready := filepath.Join(t.TempDir(), "daemon.sock")
	wrapper, _, record := startWrapper(t, "STAND_IN_DAEMON="+ready, "STAND_IN_DAEMON_MODE=exit")
	if code := exitCode(t, wrapper); code != 2 {
		t.Errorf("the wrapper exited with %d, want 2", code)
	}
	waitRecorded(t, record, "daemon start")
}
