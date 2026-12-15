// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"
)

func level(n float64) map[string]any {
	return map[string]any{"level": n, "mode": "a"}
}

func mustApply(t *testing.T, sup *supervisor, values map[string]any) {
	t.Helper()
	if refused, err := sup.apply(values); err != nil || len(refused) > 0 {
		t.Fatalf("apply(%v) = %v, %v", values, refused, err)
	}
}

func TestNoToolRunsBeforeTheFirstSet(t *testing.T) {
	sup, record := newTestSupervisor(t)

	if values := sup.values(); len(values) != 0 {
		t.Errorf("values in force before any set: %v", values)
	}
	time.Sleep(50 * time.Millisecond)
	if lines := recorded(t, record); lines != nil {
		t.Errorf("the tool ran before any set: %q", lines)
	}
}

func TestFirstSetStartsTheTool(t *testing.T) {
	sup, record := newTestSupervisor(t)

	mustApply(t, sup, level(3))
	waitRecorded(t, record, "start level=3")
	if values := sup.values(); !reflect.DeepEqual(values, level(3)) {
		t.Errorf("values in force = %v, want %v", values, level(3))
	}

	note, err := os.ReadFile(filepath.Join(sup.node.dir, "note.txt"))
	if err != nil || string(note) != "level 3\n" {
		t.Errorf("the launch's file holds %q (%v), want %q", note, err, "level 3\n")
	}
}

func TestChangedValueRestartsTheTool(t *testing.T) {
	sup, record := newTestSupervisor(t)

	mustApply(t, sup, level(3))
	waitRecorded(t, record, "start level=3")
	first := sup.tool.cmd.Process.Pid

	mustApply(t, sup, level(4))
	waitRecorded(t, record, "start level=3", "signal SIGINT", "start level=4")
	if sup.tool.cmd.Process.Pid == first {
		t.Error("the tool was not started again")
	}
	if values := sup.values(); !reflect.DeepEqual(values, level(4)) {
		t.Errorf("values in force = %v, want %v", values, level(4))
	}
}

func TestSameValuesKeepTheToolRunning(t *testing.T) {
	sup, record := newTestSupervisor(t)

	mustApply(t, sup, level(3))
	waitRecorded(t, record, "start level=3")
	first := sup.tool.cmd.Process.Pid

	mustApply(t, sup, level(3))
	if sup.tool.cmd.Process.Pid != first {
		t.Error("the tool was started again for the same values")
	}
	waitRecorded(t, record, "start level=3")
}

func TestValueTheToolRefusesChangesNothing(t *testing.T) {
	sup, record := newTestSupervisor(t)

	mustApply(t, sup, level(3))
	waitRecorded(t, record, "start level=3")
	first := sup.tool.cmd.Process.Pid

	refused, err := sup.apply(level(13))
	if err != nil || !reflect.DeepEqual(refused, map[string]string{"level": "the tool cannot do 13"}) {
		t.Fatalf("apply = %v, %v", refused, err)
	}
	if sup.tool.cmd.Process.Pid != first {
		t.Error("the tool was started again")
	}
	if values := sup.values(); !reflect.DeepEqual(values, level(3)) {
		t.Errorf("values in force = %v, want %v", values, level(3))
	}
	waitRecorded(t, record, "start level=3")
}

func TestShutdownSendsTheStopSignalAndReturnsTheToolsStatus(t *testing.T) {
	sup, record := newTestSupervisor(t, "STAND_IN_EXIT=7")

	mustApply(t, sup, level(3))
	waitRecorded(t, record, "start level=3")

	if status := sup.shutdown(); status != 7 {
		t.Errorf("shutdown returned %d, want the tool's status 7", status)
	}
	waitRecorded(t, record, "start level=3", "signal SIGINT")
	select {
	case status := <-sup.exited:
		t.Errorf("a tool the wrapper stopped was reported as exiting on its own (status %d)", status)
	default:
	}
}

func TestShutdownSendsTheSignalTheImageNames(t *testing.T) {
	sup, record := newTestSupervisor(t)
	sup.image.stop = syscall.SIGTERM

	mustApply(t, sup, level(3))
	waitRecorded(t, record, "start level=3")
	sup.shutdown()
	waitRecorded(t, record, "start level=3", "signal SIGTERM")
}

// A variable the launch sets wins over the same variable in the wrapper's
// own environment. A mapping relies on this to fix a value that the
// container's environment must not choose.
func TestLaunchEnvironmentWinsOverTheWrappersEnvironment(t *testing.T) {
	t.Setenv("STAND_IN_EXIT", "5")
	sup, record := newTestSupervisor(t, "STAND_IN_EXIT=7")

	mustApply(t, sup, level(3))
	waitRecorded(t, record, "start level=3")
	if status := sup.shutdown(); status != 7 {
		t.Errorf("the tool exited with %d, want 7: the value the launch set", status)
	}
}

func TestShutdownBeforeAnySetReturnsZero(t *testing.T) {
	sup, _ := newTestSupervisor(t)
	if status := sup.shutdown(); status != 0 {
		t.Errorf("shutdown returned %d, want 0", status)
	}
}

func TestToolThatExitsOnItsOwnReportsItsStatus(t *testing.T) {
	sup, _ := newTestSupervisor(t, "STAND_IN_MODE=exit", "STAND_IN_EXIT=3")

	mustApply(t, sup, level(3))
	select {
	case status := <-sup.exited:
		if status != 3 {
			t.Errorf("reported status %d, want 3", status)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the tool's exit was not reported")
	}
	if status := sup.shutdown(); status != 3 {
		t.Errorf("shutdown returned %d, want the tool's status 3", status)
	}
}

func TestToolThatIgnoresItsStopSignalIsKilled(t *testing.T) {
	sup, record := newTestSupervisor(t, "STAND_IN_MODE=deaf")
	sup.grace = 200 * time.Millisecond

	mustApply(t, sup, level(3))
	waitRecorded(t, record, "start level=3")

	want := 128 + int(syscall.SIGKILL)
	if status := sup.shutdown(); status != want {
		t.Errorf("shutdown returned %d, want %d", status, want)
	}
	waitRecorded(t, record, "start level=3", "signal SIGINT")
}

func TestNothingTheToolStartedOutlivesIt(t *testing.T) {
	sup, record := newTestSupervisor(t, "STAND_IN_MODE=parent")

	mustApply(t, sup, level(3))
	// The tool's own child ignores the stop signal once it is up.
	waitRecorded(t, record+".child", "start")
	var child int
	if _, err := fmt.Sscanf(recorded(t, record)[0], "child %d", &child); err != nil {
		t.Fatalf("the stand-in recorded %q", recorded(t, record))
	}

	sup.shutdown()
	deadline := time.Now().Add(10 * time.Second)
	for syscall.Kill(child, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("process %d, which the tool started, is still running", child)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestToolThatCannotStartIsAnError(t *testing.T) {
	sup, _ := newTestSupervisor(t)
	sup.image.build = func(map[string]any, node) (launch, map[string]string, error) {
		return launch{Args: []string{filepath.Join(t.TempDir(), "no-such-tool")}}, nil, nil
	}

	if refused, err := sup.apply(level(3)); err == nil || len(refused) > 0 {
		t.Fatalf("apply = %v, %v; want an error", refused, err)
	}
	if values := sup.values(); len(values) != 0 {
		t.Errorf("values in force after a failed start: %v", values)
	}
}
