// SPDX-License-Identifier: AGPL-3.0-only
package dshmanaged

import (
	"errors"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const guardArg = "--orbitrun-owned-dsh-wallet-guard-v1"

func init() {
	if len(os.Args) >= 2 && os.Args[1] == guardArg {
		os.Exit(runGuard())
	}
}

type linuxChild struct {
	life *os.File
	once sync.Once
	done chan struct{}
}

func (c *linuxChild) Done() <-chan struct{} { return c.done }
func (c *linuxChild) Stop()                 { c.once.Do(func() { c.life.Close(); <-c.done }) }
func startChild(r Runtime, dir string, args, env []string) (child, error) {
	me, e := os.Executable()
	if e != nil {
		return nil, e
	}
	rd, wr, e := os.Pipe()
	if e != nil {
		return nil, e
	}
	defer rd.Close()
	ack, send, e := os.Pipe()
	if e != nil {
		wr.Close()
		return nil, e
	}
	defer ack.Close()
	cmd := exec.Command(me, append([]string{guardArg, r.Node}, args...)...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.ExtraFiles = []*os.File{rd, send}
	if e = cmd.Start(); e != nil {
		send.Close()
		wr.Close()
		return nil, e
	}
	send.Close()
	c := &linuxChild{life: wr, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(c.done) }()
	_ = ack.SetReadDeadline(time.Now().Add(5 * time.Second))
	var buf [1]byte
	if _, e = io.ReadFull(ack, buf[:]); e != nil || buf[0] != 1 {
		c.Stop()
		return nil, errors.New("DSH launch failed")
	}
	return c, nil
}
func runGuard() int {
	// The anonymous parent-liveness pipe also closes on an ungraceful desktop
	// exit. The guard intentionally survives long enough to terminate the group.
	cwd, _ := os.Getwd()
	if len(os.Args) != 12 || !local(os.Args[2]) || !local(os.Args[3]) || os.Args[4] != "web" || os.Args[5] != "--patch" || os.Args[6] != filepath.Join(cwd, "wallet-overlay.yml") || os.Args[7] != "--host" || os.Args[8] != "127.0.0.1" || os.Args[9] != "--port" || os.Args[10] != "0" || os.Args[11] != "--no-open" {
		return 2
	}
	life, ack := os.NewFile(3, "parent-liveness"), os.NewFile(4, "private-ready")
	if life == nil || ack == nil {
		return 2
	}
	defer life.Close()
	defer ack.Close()
	if unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0) != nil {
		return 2
	}
	cmd := exec.Command(os.Args[2], os.Args[3:]...)
	cmd.Env = os.Environ()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if e := cmd.Start(); e != nil {
		return 2
	}
	_, _ = ack.Write([]byte{1})
	ack.Close()
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	stop := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, life); close(stop) }()
	select {
	case <-stop:
	case <-done:
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	<-done
	// Reap orphaned members of our own killed process group; do not reap or
	// wait for unrelated processes on the desktop.
	for {
		var status syscall.WaitStatus
		_, e := syscall.Wait4(-cmd.Process.Pid, &status, 0, nil)
		if e == syscall.EINTR {
			continue
		}
		if e != nil {
			break
		}
	}
	return 0
}

func quietProbe(*exec.Cmd) {}
