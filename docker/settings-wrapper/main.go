// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

// Command settings-wrapper serves a node's settings endpoint in front of a
// media tool that takes its settings on its command line, and supervises the
// tool and the image's daemon.
//
// It serves GET and PUT at the port and path the node's manifest declares
// (node-manifest.md section 8.2). The daemon starts first and runs for as
// long as the wrapper. The tool starts after the first successful PUT, with
// a command line built from the settings. When a later PUT changes a value,
// the wrapper stops the tool and starts it with the new command line: the
// container keeps running. On SIGTERM the wrapper stops the tool, then the
// daemon, and exits with the tool's status.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	os.Exit(run(os.Args[1:], images, listenOnPort))
}

func listenOnPort(port int) (net.Listener, error) {
	return net.Listen("tcp", fmt.Sprintf(":%d", port))
}

// run is the wrapper. It returns the wrapper's exit status: the tool's own
// status once the tool has run, 2 when the wrapper cannot start or its
// daemon stops.
func run(args []string, images map[string]image, listen func(port int) (net.Listener, error)) int {
	logger := log.New(os.Stdout, "[settings-wrapper] ", 0)

	flags := flag.NewFlagSet("settings-wrapper", flag.ContinueOnError)
	flags.SetOutput(os.Stdout)
	path := flags.String("description", "/etc/airchain/settings.json",
		"the description of the node's settings, generated from its manifest")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		logger.Printf("unexpected argument %q", flags.Arg(0))
		return 2
	}

	desc, err := loadDescription(*path)
	if err != nil {
		logger.Print(err)
		return 2
	}
	img, known := images[desc.Ref]
	if !known {
		logger.Printf("%s: no mapping for node %s", *path, desc.Ref)
		return 2
	}

	// The node's NMOS ids derive from the seed. The host name is the
	// container's, so two containers get different ids, and a tool that
	// starts again keeps them.
	seed, err := os.Hostname()
	if err != nil {
		logger.Print(err)
		return 2
	}

	dir, err := os.MkdirTemp("", "settings-wrapper-")
	if err != nil {
		logger.Print(err)
		return 2
	}
	defer os.RemoveAll(dir)

	var daemon *process
	var daemonDone <-chan struct{}
	if len(img.daemon) > 0 {
		daemon, err = startDaemon(img.daemon, img.ready, logger)
		if err != nil {
			logger.Printf("cannot start the daemon: %v", err)
			return 2
		}
		daemonDone = daemon.done
	}

	listener, err := listen(desc.Endpoint.Port)
	if err != nil {
		logger.Printf("cannot serve the settings endpoint: %v", err)
		stopDaemon(daemon, logger)
		return 2
	}

	n := node{name: desc.Name, seed: seed, env: os.Getenv, stat: os.Stat, dir: dir}
	if desc.NMOS != nil {
		n.nmos = desc.NMOS.Port
	}
	sup := newSupervisor(img, n, logger)
	served := make(chan error, 1)
	go func() { served <- http.Serve(listener, newHandler(desc, sup, logger)) }()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)

	logger.Printf("%s: settings endpoint at port %d, path %s", desc.Ref, desc.Endpoint.Port, desc.Endpoint.Path)
	if desc.NMOS != nil {
		logger.Printf("%s: NMOS APIs at port %d while the tool runs", desc.Ref, desc.NMOS.Port)
	}
	logger.Printf("no settings applied; the tool starts after the first successful PUT")

	select {
	case sig := <-signals:
		logger.Printf("received %s", signalName(sig.(syscall.Signal)))
		status := sup.shutdown()
		stopDaemon(daemon, logger)
		return status
	case status := <-sup.exited:
		stopDaemon(daemon, logger)
		return status
	case <-daemonDone:
		logger.Printf("the daemon exited on its own with status %d", daemon.status)
		sup.shutdown()
		return 2
	case err := <-served:
		logger.Printf("the settings endpoint stopped: %v", err)
		sup.shutdown()
		stopDaemon(daemon, logger)
		return 2
	}
}
