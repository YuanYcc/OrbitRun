//go:build linux

// SPDX-License-Identifier: AGPL-3.0-only
package dshmanaged

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDisconnectStopsTreeAndDeletesBridge(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	node, e := exec.LookPath("node")
	if e != nil {
		t.Skip("fixture node unavailable")
	}
	entry := filepath.Join(dir, "fixture.js")
	js := `const fs=require('fs'),{spawn}=require('child_process'); const k=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{stdio:'ignore'});fs.writeFileSync(process.env.HOME+'/pid',String(k.pid));fs.writeFileSync(process.env.ORBITRUN_DSH_STATE_FILE,'signed_out');setInterval(()=>{},1000)`
	if e = os.WriteFile(entry, []byte(js), 0600); e != nil {
		t.Fatal(e)
	}
	other := exec.Command(node, "-e", "setInterval(()=>{},60000)")
	if e = other.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { other.Process.Kill(); other.Wait() }()
	m := NewWithDetector(func() (Runtime, string) { return Runtime{node, entry, "1.2.3", dir, ">=1.0.0"}, "detected" })
	if v, _, _ := m.View(); v.State != "detected" || v.Active {
		t.Fatal(v)
	}
	if _, e = os.Stat(filepath.Join(dir, "pid")); !os.IsNotExist(e) {
		t.Fatal("passive launch")
	}
	if v := m.Connect(); !v.Active {
		t.Fatal(v)
	}
	var path string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		v, p, _ := m.View()
		if v.State == "signed_out" {
			path = p
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if path == "" {
		t.Fatal("fixture did not start")
	}
	got, _ := os.ReadFile(filepath.Join(dir, "pid"))
	pid := "/proc/" + string(got) + "/stat"
	if len(got) < 1 {
		t.Fatal("no descendant")
	}
	if v := m.Disconnect(); v.State != "off" || v.Active {
		t.Fatal(v)
	}
	if _, e = os.Stat(filepath.Dir(path)); !os.IsNotExist(e) {
		t.Fatal("bridge directory survived")
	}
	b, e := os.ReadFile(pid)
	if e == nil && !strings.Contains(string(b), ") Z ") {
		t.Fatal("live descendant")
	}
	if e := other.Process.Signal(syscall.Signal(0)); e != nil {
		t.Fatal("unrelated user process was stopped")
	}
	if v, _, _ := m.View(); v.Active {
		t.Fatal("passive relaunch")
	}
}

func TestManifestEngineCheck(t *testing.T) {
	for _, x := range []struct {
		v, r string
		want bool
	}{{"24.22.3", "^24.22.3 || >=26.13.1", true}, {"25.1.0", "^24.22.3 || >=26.13.1", false}, {"26.13.0", "^24.22.3 || >=26.13.1", false}, {"26.13.1", "^24.22.3 || >=26.13.1", true}, {"26.13.1", "*", false}, {"24.22.3", "^24.22.3 || !!invalid", false}} {
		if satisfies(x.v, x.r) != x.want {
			t.Fatal(x)
		}
	}
}
