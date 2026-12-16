// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"log"
	"os"
	"syscall"
	"time"
)

// daemonGrace is how long a daemon has to exit after SIGTERM, and how long
// the wrapper waits for it to be ready.
const daemonGrace = 10 * time.Second

// startDaemon starts the image's daemon and waits until the path ready
// exists. A ready file left by an earlier run is deleted first. The daemon's
// standard output goes through a discoveryLog.
func startDaemon(args []string, ready string, logger *log.Logger) (*process, error) {
	if ready != "" {
		if err := os.Remove(ready); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	daemon, err := spawn(args, nil, &discoveryLog{out: os.Stdout, logger: logger})
	if err != nil {
		return nil, err
	}
	logger.Printf("started the daemon (pid %d): %q", daemon.cmd.Process.Pid, args)

	deadline := time.After(daemonGrace)
	for ready != "" {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		select {
		case <-daemon.done:
			return nil, fmt.Errorf("the daemon exited with status %d before %s existed", daemon.status, ready)
		case <-deadline:
			stopDaemon(daemon, logger)
			return nil, fmt.Errorf("the daemon is not ready after %s: %s does not exist", daemonGrace, ready)
		case <-time.After(20 * time.Millisecond):
		}
	}
	return daemon, nil
}

// stopDaemon stops the daemon with SIGTERM, when there is one and it runs.
func stopDaemon(daemon *process, logger *log.Logger) {
	if daemon == nil {
		return
	}
	select {
	case <-daemon.done:
		return
	default:
	}
	daemon.terminate(syscall.SIGTERM, daemonGrace, logger, "the daemon")
}
