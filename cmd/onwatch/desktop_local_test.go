// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDesktopBackend(t *testing.T) {
	if root := os.Getenv("ORBITRUN_DESKTOP_TEST_ROOT"); root != "" {
		desktopBackendFixture(t, root)
		return
	}
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDesktopBackend$")
	cmd.Dir = root
	cmd.Env = []string{"ORBITRUN_DESKTOP_TEST_ROOT=" + root, "HOME=" + root, "USERPROFILE=" + root,
		"LOCALAPPDATA=" + root, "APPDATA=" + root, "TMPDIR=" + root, "TEMP=" + root, "TMP=" + root,
		"SystemRoot=" + os.Getenv("SystemRoot"), "PATH=" + os.Getenv("PATH"), testScratchHomeEnv + "=" + root}
	log, err := os.Create(filepath.Join(root, "subprocess.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer func() {
		cancel()
		if t.Failed() {
			b, _ := os.ReadFile(log.Name())
			t.Logf("desktop subprocess:\n%s", b)
		}
	}()
	readiness := filepath.Join(root, "test-url")
	var entry []string
	for ctx.Err() == nil && len(entry) != 2 {
		b, _ := os.ReadFile(readiness)
		entry = strings.Fields(string(b))
		if len(entry) != 2 {
			select {
			case err := <-done:
				t.Fatalf("desktop exited early: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	if len(entry) != 2 {
		t.Fatal("desktop did not expose its readiness fixture")
	}
	base, ticket := entry[0], entry[1]
	jar, _ := cookiejar.New(nil)
	// A race-instrumented bcrypt call on a shared runner can exceed a second.
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}, Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	var ready bool
	for i := 0; i < 80; i++ {
		if res, err := client.Get(base + "/api/v1/health"); err == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				ready = true
				break
			}
		}
	}
	if !ready {
		t.Fatal("desktop did not become healthy")
	}
	check := func(path string, status int) string {
		t.Helper()
		res, err := client.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s got status %d, want %d", strings.Split(path, "/")[1], res.StatusCode, status)
		}
		b, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	check("/", 302)
	if chrome := os.Getenv("ORBITRUN_DESKTOP_TEST_CHROME"); chrome != "" {
		chromeCmd := exec.CommandContext(ctx, chrome, "--headless", "--no-sandbox", "--disable-background-networking",
			"--no-first-run", "--disable-sync", "--no-proxy-server", "--user-data-dir="+filepath.Join(root, "test-chrome"),
			"--dump-dom", base+"/_orbitrun/desktop/"+ticket)
		body, err := chromeCmd.Output()
		if err != nil {
			t.Fatalf("Chromium did not render dashboard: %v", err)
		}
		if !strings.Contains(string(body), "agent-monitor") || !strings.Contains(string(body), "handoff-workbench") {
			t.Fatal("Chromium did not land on the authenticated dashboard")
		}
	} else {
		check("/_orbitrun/desktop/"+ticket, 302)
		body := check("/", 200)
		if !strings.Contains(body, "agent-monitor") || !strings.Contains(body, "handoff-workbench") {
			t.Fatal("dashboard missing existing core widgets")
		}
		check("/api/v1/agents", 200)
	}
	check("/_orbitrun/desktop/"+ticket, 404)
	if err := os.WriteFile(filepath.Join(root, "test-stop"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("desktop did not shut down")
	}
	client.CloseIdleConnections()
	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(base, "http://"), time.Second)
	if err == nil {
		conn.Close()
		t.Fatal("desktop listener remains open")
	}
}

func desktopBackendFixture(t *testing.T, root string) {
	instance, err := newDesktopInstance(root)
	if err != nil {
		t.Fatal(err)
	}
	defer instance.listener.Close()
	desktopRun = instance
	defer func() { desktopRun = nil }()
	ready := filepath.Join(root, "test-url")
	if err := os.WriteFile(ready+".tmp", []byte("http://"+instance.listener.Addr().String()+"\n"+instance.ticket), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(ready+".tmp", ready); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			if _, err := os.Stat(filepath.Join(root, "test-stop")); err == nil {
				close(instance.stop)
				return
			} else if !errors.Is(err, os.ErrNotExist) {
				close(instance.stop)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	if err := runWithCrashCapture(); err != nil {
		t.Fatal(err)
	}
}
