// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"log"
	"os"
	"os/exec"
	"reflect"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// launch is how the tool is started for one set of settings.
type launch struct {
	Args  []string          // the command line; Args[0] is the program
	Env   []string          // KEY=VALUE entries added to the wrapper's environment
	Files map[string][]byte // files written before the tool starts, keyed by path
}

// node is what a mapping knows about the node besides its settings.
type node struct {
	name string // metadata.name of the manifest: the group name of every group hint
	seed string // the NMOS node seed, from which the node's NMOS ids derive
	nmos int    // the port the NMOS APIs are served on

	env  func(string) string               // the container's environment
	stat func(string) (os.FileInfo, error) // looks at a path in the container
	dir  string                            // a directory the launch may place files in
}

// image is what the wrapper knows about one image's tool.
type image struct {
	// build turns a complete, valid set of values into the tool's launch.
	// It names every setting whose value the tool cannot apply, with the
	// reason.
	build func(values map[string]any, n node) (launch, map[string]string, error)

	// stop is the signal on which the tool closes its flows and files.
	stop syscall.Signal

	// daemon is the command line of a process that runs for as long as the
	// wrapper: it starts before the settings endpoint is served and stops
	// after the tool. Empty: none.
	daemon []string

	// ready is a path that exists once the daemon is ready, such as its
	// socket. The wrapper waits for it before it serves the endpoint.
	ready string
}

// supervisor owns the tool. It starts it on the first applied set of
// settings, starts it again when a later set differs, and stops it when the
// wrapper is told to stop.
type supervisor struct {
	image image
	node  node
	log   *log.Logger

	// grace is how long the tool has to exit after its stop signal.
	grace time.Duration

	// exited receives the tool's exit status when it exits on its own.
	exited chan int

	mu      sync.Mutex
	inForce map[string]any
	tool    *process
}

// process is a program the wrapper started, in a process group of its own.
type process struct {
	cmd      *exec.Cmd
	done     chan struct{} // closed when the process has exited
	status   int           // valid once done is closed
	stopping atomic.Bool   // the wrapper asked the process to stop
}

func newSupervisor(img image, n node, logger *log.Logger) *supervisor {
	return &supervisor{
		image:  img,
		node:   n,
		log:    logger,
		grace:  10 * time.Second,
		exited: make(chan int, 1),
	}
}

// values returns the settings in force: none before the first applied set.
func (s *supervisor) values() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	values := make(map[string]any, len(s.inForce))
	for id, value := range s.inForce {
		values[id] = value
	}
	return values
}

// apply puts a complete, valid set of values in force. When the tool refuses
// a value, apply returns the reasons and changes nothing. Otherwise it starts
// the tool, or stops it and starts it again when the values differ from the
// ones in force.
func (s *supervisor) apply(values map[string]any) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next, refused, err := s.image.build(values, s.node)
	if err != nil || len(refused) > 0 {
		return refused, err
	}

	if s.running() {
		if reflect.DeepEqual(values, s.inForce) {
			s.log.Printf("the settings are the ones in force; the tool keeps running")
			return nil, nil
		}
		s.log.Printf("a setting changed; restarting the tool")
		s.tool.terminate(s.image.stop, s.grace, s.log, "the tool")
	}

	tool, err := s.start(next)
	if err != nil {
		s.tool, s.inForce = nil, nil
		return nil, err
	}
	s.tool, s.inForce = tool, values
	return nil, nil
}

// shutdown stops the tool and returns its exit status, or 0 when the tool
// never ran.
func (s *supervisor) shutdown() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tool == nil {
		return 0
	}
	if s.running() {
		s.tool.terminate(s.image.stop, s.grace, s.log, "the tool")
	}
	return s.tool.status
}

func (s *supervisor) running() bool {
	if s.tool == nil {
		return false
	}
	select {
	case <-s.tool.done:
		return false
	default:
		return true
	}
}

func (s *supervisor) start(next launch) (*process, error) {
	for path, content := range next.Files {
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return nil, err
		}
	}
	tool, err := spawn(next.Args, next.Env, nil)
	if err != nil {
		return nil, err
	}
	s.log.Printf("started the tool (pid %d): %q", tool.cmd.Process.Pid, next.Args)
	go func() {
		<-tool.done
		if !tool.stopping.Load() {
			s.log.Printf("the tool exited on its own with status %d", tool.status)
			select {
			case s.exited <- tool.status:
			default:
			}
		}
	}()
	return tool, nil
}

// spawn starts a program with env added to the wrapper's environment. The
// program gets its own process group, so that a signal meant for the
// wrapper reaches it only through the wrapper, and a stop signal reaches
// every process it started. Its standard output goes through filter, when
// there is one.
func spawn(args, env []string, filter *discoveryLog) (*process, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = os.Stdout
	if filter != nil {
		cmd.Stdout = filter
	}
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &process{cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		if filter != nil {
			filter.flush()
		}
		p.status = exitStatus(cmd.ProcessState)
		close(p.done)
	}()
	return p, nil
}

// terminate sends the process its stop signal and waits for it to exit. A
// process that is still running after the grace period is killed. Nothing
// the process started outlives it.
func (p *process) terminate(sig syscall.Signal, grace time.Duration, logger *log.Logger, what string) {
	p.stopping.Store(true)
	group := -p.cmd.Process.Pid

	logger.Printf("stopping %s with %s", what, signalName(sig))
	_ = syscall.Kill(group, sig)

	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-p.done:
	case <-timer.C:
		logger.Printf("%s is still running after %s; killing it", what, grace)
	}
	_ = syscall.Kill(group, syscall.SIGKILL)
	<-p.done
	logger.Printf("%s exited with status %d", what, p.status)
}

// exitStatus is the process's exit code, or 128 plus the signal number when
// a signal ended it, as a shell reports it.
func exitStatus(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return state.ExitCode()
}

func signalName(sig syscall.Signal) string {
	switch sig {
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGTERM:
		return "SIGTERM"
	}
	return sig.String()
}
