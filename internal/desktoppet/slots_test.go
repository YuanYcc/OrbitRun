//go:build linux || windows

// SPDX-License-Identifier: AGPL-3.0-only
package desktoppet

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

func TestSlotHelper(t *testing.T) {
	dir := os.Getenv("ORBITRUN_SLOT_TEST_CHILD")
	if dir == "" {
		return
	}
	f, e := acquireSlot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	fmt.Println("ready")
	time.Sleep(30 * time.Second)
}
func TestConcurrentSlotsAndCrashRelease(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestSlotHelper$")
	cmd.Env = append(os.Environ(), "ORBITRUN_SLOT_TEST_CHILD="+dir)
	out, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	sc := bufio.NewScanner(out)
	if !sc.Scan() || sc.Text() != "ready" {
		t.Fatal("child did not acquire")
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var leases []*os.File
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f, e := acquireSlot(dir)
			if e == nil {
				mu.Lock()
				leases = append(leases, f)
				mu.Unlock()
			} else if !errors.Is(e, ErrDesktopFull) {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	defer func() {
		for _, f := range leases {
			f.Close()
		}
	}()
	if len(leases) != 1 {
		t.Fatalf("got %d additional slots while child alive", len(leases))
	}
	if e := cmd.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	cmd.Wait()
	f, e := acquireSlot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if _, e = acquireSlot(dir); !errors.Is(e, ErrDesktopFull) {
		t.Fatalf("third allowed: %v", e)
	}
}
