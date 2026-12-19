// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/continuation/localstore"
	"github.com/onllm-dev/onwatch/v2/internal/queue"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"golang.org/x/crypto/bcrypt"
)

const (
	linkUI     = "/api/v1/ui-emimap"
	linkHealth = "/_orbitrun/emimap/v1/health"
	linkAgents = "/_orbitrun/emimap/v1/agents?view=summary"
	linkQuota  = "/_orbitrun/emimap/v1/quota?provider=codex&quota=five_hour"
	linkQueue  = "/_orbitrun/emimap/v1/queue?view=summary"
	linkJob    = `{"mode":"manual","project":"EMIMAP 本机","priority":4,"reserved":0.1,"min_remaining":0.12,"task_type":"test"}`
)

type emimapDesktopTest struct {
	root, base   string
	session, app *http.Client
	stop         func()
}

func privateEMIMAPRoot(t *testing.T) string {
	t.Helper()
	// In particular, Darwin's system temp directory can have a symlinked parent.
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "profile")
	if err := localstore.MkdirPrivate(root); err != nil {
		t.Fatal(err)
	}
	return root
}

func launchEMIMAPDesktop(t *testing.T, root string, experimental bool) *emimapDesktopTest {
	t.Helper()
	db, err := store.New(filepath.Join(root, "orbitrun.db"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	for i := 4; i > 0; i-- {
		addQuotaObservation(t, db, 1, "five_hour", now.Add(-time.Duration(i)*time.Minute), now.Add(2*time.Hour), 36)
	}
	addQuotaObservation(t, db, 1, "seven_day", now.Add(-time.Minute), now.Add(48*time.Hour), 89.5)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	pwd := rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(db, nil, logger, nil, &config.Config{Experimental: experimental, PollInterval: time.Minute})
	server := NewServer(0, h, logger, "desktop", string(hash), "127.0.0.1", "", rand.Text(), nil)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	ticket := fmt.Sprintf("%x", sha256.Sum256([]byte(rand.Text())))
	go func() { done <- server.StartDesktop(ln, ticket, "desktop", pwd) }()
	jar, _ := cookiejar.New(nil)
	localClient := func() *http.Client {
		return &http.Client{
			Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	d := &emimapDesktopTest{root: root, base: "http://" + ln.Addr().String(), session: localClient(), app: localClient()}
	d.session.Jar = jar
	d.stop = sync.OnceFunc(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Error(err)
		}
		select {
		case err := <-done:
			if !errors.Is(err, http.ErrServerClosed) {
				t.Error("unexpected desktop termination")
			}
		case <-ctx.Done():
			t.Error("desktop did not stop")
		}
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(d.stop)
	res, err := d.session.Get(d.base + desktopLoginPrefix + ticket)
	if err != nil {
		t.Fatal("could not open desktop session")
	}
	res.Body.Close()
	if res.StatusCode != http.StatusFound || len(res.Cookies()) == 0 {
		t.Fatal("desktop sign-in failed")
	}
	return d
}

func (d *emimapDesktopTest) key(t *testing.T, enabled bool) string {
	t.Helper()
	path := filepath.Join(d.root, "emimap-link.json")
	meta, err := os.Lstat(path)
	if err != nil {
		t.Fatal("no discovery file in desktop profile")
	}
	if !meta.Mode().IsRegular() || runtime.GOOS != "windows" && meta.Mode().Perm() != 0600 {
		t.Error("discovery file must be private")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Version, Port int
		Key           string
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &data) != nil || json.Unmarshal(raw, &fields) != nil || data.Version != 1 ||
		"http://127.0.0.1:"+strconv.Itoa(data.Port) != d.base {
		t.Fatal("invalid discovery file")
	}
	if enabled {
		b, err := hex.DecodeString(data.Key)
		if err != nil || len(b) != 32 || strings.ToLower(data.Key) != data.Key || len(fields) != 3 {
			t.Fatal("expected private 32-byte link key")
		}
	} else if _, has := fields["key"]; has || len(fields) != 2 {
		t.Fatal("unapproved discovery must omit the key")
	}
	return data.Key
}

func (d *emimapDesktopTest) toggle(t *testing.T, enabled bool) string {
	t.Helper()
	r := d.uiRequest(fmt.Sprintf(`{"enabled":%t}`, enabled))
	raw := expectEMIMAP(t, d.session, r, http.StatusOK)
	key := d.key(t, enabled)
	if !bytes.Contains(raw, []byte(fmt.Sprintf(`"enabled":%t`, enabled))) || enabled && bytes.Contains(raw, []byte(key)) {
		t.Fatal("incorrect or unsafe toggle response")
	}
	return key
}

func (d *emimapDesktopTest) uiRequest(body string) *http.Request {
	r, _ := http.NewRequest("PUT", d.base+linkUI, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Requested-With", "OrbitRun-EMIMAP")
	r.Header.Set("Origin", d.base)
	return r
}

func expectEMIMAP(t *testing.T, cl *http.Client, r *http.Request, want int) []byte {
	t.Helper()
	res, err := cl.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want {
		t.Fatalf("%s %s got %d, want %d", r.Method, r.URL.Path, res.StatusCode, want)
	}
	if want == 200 && strings.HasPrefix(r.URL.Path, "/_orbitrun/emimap/") && !strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
		t.Error("private data could be cached")
	}
	return raw
}

// This models the other process. Use only the published protocol and manifest.
func (d *emimapDesktopTest) signed(path, key, body, id string, skew int64) *http.Request {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r, _ := http.NewRequest(method, d.base+path, strings.NewReader(body))
	timestamp := strconv.FormatInt(time.Now().Unix()+skew, 10)
	nonce := strings.ReplaceAll(uuid.NewString(), "-", "")
	r.Header.Set("X-EMIMAP-Nonce", nonce)
	r.Header.Set("X-EMIMAP-Time", timestamp)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if id != "" {
		r.Header.Set("Idempotency-Key", id)
	}
	raw, _ := hex.DecodeString(key)
	mac := hmac.New(sha256.New, raw)
	fmt.Fprintf(mac, "%s\n%s\n%s\n%s\n%s\n%x", method, path, timestamp, nonce, id, sha256.Sum256([]byte(body)))
	r.Header.Set("Authorization", fmt.Sprintf("EMIMAP %x", mac.Sum(nil)))
	return r
}

func TestDesktopEMIMAPLifecycle(t *testing.T) {
	root := privateEMIMAPRoot(t)
	d := launchEMIMAPDesktop(t, root, true)
	d.key(t, false)
	expectEMIMAP(t, d.app, d.signed(linkHealth, strings.Repeat("ab", 32), "", "", 0), 401)
	key := d.toggle(t, true)
	if d.toggle(t, true) != key {
		t.Error("redundant approval changed key")
	}
	expectEMIMAP(t, d.app, d.signed(linkHealth, key, "", "", 0), 200)
	d.stop()
	if _, err := os.Lstat(filepath.Join(root, "emimap-link.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("manifest outlived its listener")
	}
	d = launchEMIMAPDesktop(t, root, true)
	next := d.key(t, true)
	if next == key {
		t.Error("desktop restart reused key")
	}
	expectEMIMAP(t, d.app, d.signed(linkHealth, key, "", "", 0), 401)
	expectEMIMAP(t, d.app, d.signed(linkHealth, next, "", "", 0), 200)
	d.toggle(t, false)
	expectEMIMAP(t, d.app, d.signed(linkHealth, next, "", "", 0), 401)
	if d.toggle(t, true) == next {
		t.Error("re-enabling the link reused key")
	}
	d.toggle(t, false)
	d.stop()
	launchEMIMAPDesktop(t, root, true).key(t, false)
}

func TestDesktopEMIMAPManualOnly(t *testing.T) {
	d := launchEMIMAPDesktop(t, privateEMIMAPRoot(t), true)
	key := d.toggle(t, true)
	for _, body := range []string{
		strings.Replace(linkJob, "manual", "auto", 1), strings.Replace(linkJob, "manual", "recommended", 1),
		strings.Replace(linkJob, `"test"`, `"shell"`, 1), strings.Replace(linkJob, `"priority":4`, `"priority":6`, 1),
		strings.Replace(linkJob, `"reserved":0.1`, `"reserved":-1`, 1), strings.Replace(linkJob, "EMIMAP 本机", "/tmp/source", 1),
		strings.Replace(linkJob, `"min_remaining":0.12`, `"min_remaining":0`, 1), strings.TrimSuffix(linkJob, "}") + `,"command":["echo"]}`,
		strings.TrimSuffix(linkJob, "}") + `,"budget":0}`, strings.TrimSuffix(linkJob, "}") + `,"task_cost":0.01}`,
		strings.TrimSuffix(linkJob, "}") + `,"authorized":true}`, linkJob + linkJob,
	} {
		expectEMIMAP(t, d.app, d.signed(linkQueue, key, body, uuid.NewString(), 0), 400)
	}
	for _, id := range []string{"", "not-a-key", strings.ToUpper(uuid.NewString())} {
		expectEMIMAP(t, d.app, d.signed(linkQueue, key, linkJob, id, 0), 400)
	}
	list := expectEMIMAP(t, d.app, d.signed(linkQueue, key, "", "", 0), 200)
	if !bytes.Contains(list, []byte(`"total":0`)) {
		t.Fatal("unsafe request wrote the queue")
	}
	id := uuid.NewString()
	for range 2 {
		raw := expectEMIMAP(t, d.app, d.signed(linkQueue, key, linkJob, id, 0), 200)
		if !bytes.Contains(raw, []byte("manual-"+id)) || !bytes.Contains(raw, []byte(`"total":1`)) ||
			bytes.Contains(raw, []byte("command")) || bytes.Contains(raw, []byte("authorized")) {
			t.Error("missing or unsafe receipt")
		}
	}
	expectEMIMAP(t, d.app, d.signed(linkQueue, key, strings.Replace(linkJob, "本机", "重试", 1), id, 0), 409)
	file, err := queue.Load(filepath.Join(d.root, "queue.json"))
	if err != nil || len(file.Jobs) != 1 || file.Jobs[0].Mode != "manual" || file.Jobs[0].Authorized || len(file.Jobs[0].Command) > 0 || len(file.Budgets) > 0 {
		t.Fatal("not exactly one manual reservation")
	}
}

func TestDesktopEMIMAPApproval(t *testing.T) {
	d := launchEMIMAPDesktop(t, privateEMIMAPRoot(t), false)
	req := func() *http.Request { return d.uiRequest(`{"enabled":true}`) }
	expectEMIMAP(t, d.app, req(), 401)
	for name, value := range map[string]string{
		"X-Requested-With": "unrelated", "Origin": "https://example.invalid", "Content-Type": "text/plain", "X-Forwarded-For": "203.0.113.8",
	} {
		r := req()
		r.Header.Set(name, value)
		want := 403
		if name == "X-Forwarded-For" {
			want = 404
		}
		expectEMIMAP(t, d.session, r, want)
	}
	for _, body := range []string{"{}", `{"enabled":null}`, `{"enabled":true,"action":"run"}`, `{"enabled":true}{}`} {
		expectEMIMAP(t, d.session, d.uiRequest(body), 400)
	}
	d.key(t, false)
	key := d.toggle(t, true)
	r, _ := http.NewRequest("GET", d.base+linkUI, nil)
	data := expectEMIMAP(t, d.session, r, 200)
	if !bytes.Contains(data, []byte(`"queue":false`)) || bytes.Contains(data, []byte(key)) {
		t.Error("invalid permission view")
	}
	for _, r := range []*http.Request{
		d.signed(linkQueue, key, "", "", 0),
		d.signed(linkQueue, key, linkJob, uuid.NewString(), 0),
	} {
		expectEMIMAPProof(t, d.app, r, 404, key)
	}
	if _, err := os.Stat(filepath.Join(d.root, "queue.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("queue written despite disabled experiment")
	}
}

func expectEMIMAPProof(t *testing.T, cl *http.Client, r *http.Request, want int, key string) []byte {
	t.Helper()
	res, err := cl.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if res.StatusCode != want || err != nil {
		t.Fatalf("%s got %d want %d", r.URL.Path, res.StatusCode, want)
	}
	raw, _ := hex.DecodeString(key)
	mac := hmac.New(sha256.New, raw)
	fmt.Fprintf(mac, "orbitrun-v1\n%s", r.Header.Get("X-EMIMAP-Nonce"))
	if res.Header.Get("X-EMIMAP-Proof") != hex.EncodeToString(mac.Sum(nil)) || res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("missing server proof or unsafe browser access")
	}
	return b
}

func TestDesktopEMIMAPProtocol(t *testing.T) {
	d := launchEMIMAPDesktop(t, privateEMIMAPRoot(t), true)
	key := d.toggle(t, true)
	for _, path := range []string{linkHealth, linkAgents, linkQuota, linkQueue} {
		body := expectEMIMAPProof(t, d.app, d.signed(path, key, "", "", 0), 200, key)
		for _, private := range []string{d.root, key, `"evidence"`, `"installation"`, `"account_status"`, `"account_wallet_state"`, `"local_usage"`, `"api_wallet"`, `"dsh_connection"`} {
			if bytes.Contains(body, []byte(private)) {
				t.Error("unexpected private field in app response")
			}
		}
		if path == linkAgents && (!bytes.Contains(body, []byte(`"remaining_percent":64`)) || !bytes.Contains(body, []byte(`"remaining_percent":10.5`))) {
			t.Error("quota windows missing")
		}
	}
	for _, path := range []string{"/api/v1/dispatch", "/api/v1/agents", "/api/v1/health", linkUI, linkHealth + "?x", linkQueue + "&x=1", linkAgents + "&view=summary", strings.Split(linkQueue, "?")[0], strings.Replace(linkQuota, "codex", "anthropic", 1), linkHealth + "/../queue"} {
		expectEMIMAP(t, d.app, d.signed(path, key, "", "", 0), 404)
	}
	for _, skew := range []int64{-60, 60} {
		expectEMIMAP(t, d.app, d.signed(linkHealth, key, "", "", skew), 401)
	}
	for _, header := range []string{"Authorization", "X-EMIMAP-Time", "X-EMIMAP-Nonce"} {
		r := d.signed(linkHealth, key, "", "", 0)
		r.Header.Add(header, r.Header.Get(header))
		expectEMIMAP(t, d.app, r, 401)
	}
	for _, header := range []string{"Origin", "X-Forwarded-For", "Forwarded", "X-Real-IP"} {
		r := d.signed(linkHealth, key, "", "", 0)
		r.Header.Set(header, "https://example.invalid")
		expectEMIMAP(t, d.app, r, 403)
	}
	r := d.signed(linkHealth, key, "", "", 0)
	r.Host = "localhost"
	expectEMIMAP(t, d.app, r, 400)
	r = d.signed(linkHealth, key, "", "", 0)
	r.Header.Del("Authorization")
	expectEMIMAP(t, d.session, r, 401)
	r = d.signed(linkHealth, key, "", "", 0)
	r.URL.Path = strings.Split(linkAgents, "?")[0]
	r.URL.RawQuery = "view=summary"
	expectEMIMAP(t, d.app, r, 401)
	r = d.signed(linkQueue, key, linkJob, uuid.NewString(), 0)
	r.Header.Set("Idempotency-Key", uuid.NewString())
	expectEMIMAP(t, d.app, r, 401)
	r = d.signed(linkQueue, key, linkJob, uuid.NewString(), 0)
	r.Body = io.NopCloser(strings.NewReader(strings.Replace(linkJob, "本机", "伪造", 1)))
	expectEMIMAP(t, d.app, r, 401)
	r = d.signed(linkQueue, key, linkJob, uuid.NewString(), 0)
	r.Header.Add("Idempotency-Key", uuid.NewString())
	expectEMIMAP(t, d.app, r, 400)
	r = d.signed(linkQueue, key, linkJob, uuid.NewString(), 0)
	r.Header.Set("Content-Type", "text/plain")
	expectEMIMAP(t, d.app, r, 400)
	r = d.signed(linkQueue, key, linkJob+strings.Repeat(" ", 4096), uuid.NewString(), 0)
	expectEMIMAP(t, d.app, r, 400)
	// A failed MAC must not burn another client's nonce.
	r = d.signed(linkHealth, key, "", "", 24)
	forged := r.Clone(t.Context())
	forged.Header.Set("Authorization", "EMIMAP "+strings.Repeat("00", 32))
	expectEMIMAP(t, d.app, forged, 401)
	expectEMIMAPProof(t, d.app, r, 200, key)
	expectEMIMAP(t, d.app, r, 403)
}

func TestDesktopEMIMAPConcurrent(t *testing.T) {
	d := launchEMIMAPDesktop(t, privateEMIMAPRoot(t), true)
	key := d.toggle(t, true)
	id := uuid.NewString()
	const n = 16
	status := make(chan int, n)
	r := d.signed(linkQueue, key, linkJob, id, 0)
	for range n {
		req := r.Clone(t.Context())
		req.Body, _ = r.GetBody()
		go func() {
			res, err := d.app.Do(req)
			if err != nil {
				status <- 0
				return
			}
			res.Body.Close()
			status <- res.StatusCode
		}()
	}
	counts := map[int]int{}
	for range n {
		counts[<-status]++
	}
	if counts[200] != 1 || counts[403] != n-1 {
		t.Fatalf("expected exactly one accepted nonce, got %v", counts)
	}
	// The operation can be retried only with a new nonce and the same key.
	expectEMIMAPProof(t, d.app, d.signed(linkQueue, key, linkJob, id, 0), 200, key)
}

func TestDesktopEMIMAPUnsafeProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions")
	}
	root := privateEMIMAPRoot(t)
	if err := os.Chmod(root, 0755); err != nil {
		t.Fatal(err)
	}
	d := launchEMIMAPDesktop(t, root, true)
	expectEMIMAP(t, d.session, d.uiRequest(`{"enabled":true}`), 503)
	if _, err := os.Lstat(filepath.Join(root, "emimap-link.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("link published in shared profile")
	}
}

// TestDesktopEMIMAPFixture is opt-in and confined to an empty, private profile.
// Simulate the authenticated desktop switch by creating allow or revoke. Create
// stop to shut down. No key, ticket, cookie or signed request is logged.
func TestDesktopEMIMAPFixture(t *testing.T) {
	root := os.Getenv("ORBITRUN_EMIMAP_FIXTURE_ROOT")
	if root == "" {
		t.Skip("set ORBITRUN_EMIMAP_FIXTURE_ROOT to a new private directory")
	}
	if !filepath.IsAbs(root) {
		t.Fatal("fixture requires an absolute path")
	}
	dir, _, err := localstore.OpenDir(root)
	if err != nil {
		t.Fatal("fixture requires a private local directory")
	}
	defer dir.Close()
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal("fixture requires an empty profile")
	}
	d := launchEMIMAPDesktop(t, root, true)
	d.key(t, false)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Minute)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, name := range []string{"stop", "revoke", "allow"} {
				info, err := dir.Lstat(name)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
					t.Fatal("invalid fixture signal")
				}
				if name != "stop" {
					d.toggle(t, name == "allow")
				}
				if dir.Remove(name) != nil {
					t.Fatal("failed to clear fixture signal")
				}
				if name == "stop" {
					return
				}
			}
		}
	}
}

func TestDesktopEMIMAPDiscoveryOwnership(t *testing.T) {
	// A prior crash or replacement listener must never give an old process
	// authority to delete a different profile's manifest.
	path := privateEMIMAPRoot(t)
	open := func(port int) *desktopEMIMAP {
		root, dir, err := localstore.OpenDir(path)
		if err != nil {
			t.Fatal(err)
		}
		l := &desktopEMIMAP{root: root, dir: dir, port: port}
		if err := l.publish(true); err != nil {
			root.Close()
			t.Fatal(err)
		}
		t.Cleanup(l.close)
		return l
	}
	name := filepath.Join(path, "emimap-link.json")
	canary := filepath.Join(path, "unrelated")
	if err := os.WriteFile(canary, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(canary, name); err != nil {
			t.Fatal(err)
		}
	}
	first := open(32001)
	second := open(32002)
	first.close()
	d := &emimapDesktopTest{base: "http://127.0.0.1:32002", root: path}
	d.key(t, true)
	second.close()
	if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
		t.Error("owned manifest not removed")
	}
	if data, err := os.ReadFile(canary); err != nil || string(data) != "unchanged" {
		t.Error("wrote through stale symlink")
	}

	third := open(32003)
	before, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, bytes.Repeat([]byte("!"), int(before.Size())), 0600); err != nil {
		t.Fatal(err)
	}
	third.close()
	if _, err := os.Stat(name); err != nil {
		t.Error("removed overwritten manifest")
	}
}

func TestDesktopEMIMAPReplayLimit(t *testing.T) {
	link := &desktopEMIMAP{seen: make(map[string]int64)}
	for i := range emimapReplayLimit {
		if !link.acceptNonce(strconv.Itoa(i), 0, 60) {
			t.Fatal("replay window filled early")
		}
	}
	if link.acceptNonce("new", 60, 120) || link.acceptNonce("0", 60, 120) {
		t.Fatal("evicted an active nonce")
	}
	if !link.acceptNonce("new", 61, 121) || len(link.seen) != 1 {
		t.Fatal("expired replay window was not reclaimed")
	}
}

func TestDesktopEMIMAPRevokeOnDiskError(t *testing.T) {
	d := launchEMIMAPDesktop(t, privateEMIMAPRoot(t), true)
	key := d.toggle(t, true)
	name := filepath.Join(d.root, "emimap-link.json")
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(name, 0700); err != nil {
		t.Fatal(err)
	}
	expectEMIMAP(t, d.session, d.uiRequest(`{"enabled":false}`), 503)
	expectEMIMAP(t, d.app, d.signed(linkHealth, key, "", "", 0), 401)
	if err := os.Remove(name); err != nil {
		t.Fatal("foreign replacement removed during revoke")
	}
	d.toggle(t, false)
	d.key(t, false)
}

func TestDesktopEMIMAPStrictInput(t *testing.T) {
	d := launchEMIMAPDesktop(t, privateEMIMAPRoot(t), true)
	for _, body := range []string{`{"enabled":false,"enabled":true}`, `{"Enabled":true}`} {
		expectEMIMAP(t, d.session, d.uiRequest(body), 400)
	}
	key := d.toggle(t, true)
	for _, body := range []string{
		strings.Replace(linkJob, `"mode":"manual"`, `"mode":"auto","mode":"manual"`, 1),
		strings.Replace(linkJob, `"mode":"manual"`, `"Mode":"manual"`, 1),
		strings.TrimSuffix(linkJob, "}") + `,"resets_at":null}`,
		strings.TrimSuffix(linkJob, "}") + `,"resets_at":""}`,
	} {
		expectEMIMAP(t, d.app, d.signed(linkQueue, key, body, uuid.NewString(), 0), 400)
	}
	body := strings.TrimSuffix(linkJob, "}") + `,"resets_at":"2030-01-01T00:00:00.000Z"}`
	expectEMIMAPProof(t, d.app, d.signed(linkQueue, key, body, uuid.NewString(), 0), 200, key)
}
