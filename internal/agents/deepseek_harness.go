// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

const deepSeekHarnessID = "deepseek-harness"

const (
	dshSessionLimit = 8
	dshLogLimit     = 4 << 20
	dshDirLimit     = 512
)

// DSHUsage covers the selected local session logs only; it never implies a billing period or account balance.
type DSHUsage struct {
	Sessions int             `json:"sessions"`
	Partial  bool            `json:"partial"`
	Models   []DSHModelUsage `json:"models"`
}

type DSHModelUsage struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	Attempts      int    `json:"attempts"`
	UncachedInput int64  `json:"uncached_input_tokens"`
	CacheRead     int64  `json:"cache_read_tokens"`
	CacheWrite    int64  `json:"cache_write_tokens"`
	Output        int64  `json:"output_tokens"`
}

type dshUsage struct {
	In    *int64 `json:"inputTokens"`
	Out   *int64 `json:"outputTokens"`
	Read  int64  `json:"cacheReadTokens"`
	Write int64  `json:"cacheWriteTokens"`
}

type dshModel struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type dshEvent struct {
	Type    string `json:"type"`
	Version int    `json:"version"`
	Data    struct {
		Turn   *int      `json:"turn"`
		Step   *int      `json:"step"`
		Usage  *dshUsage `json:"usage"`
		Header struct {
			Config dshModel `json:"config"`
		} `json:"header"`
		Message struct {
			Source struct {
				Kind string `json:"kind"`
				dshModel
			} `json:"source"`
		} `json:"message"`
		Stream []struct {
			Chunk struct {
				Type  string    `json:"type"`
				Usage *dshUsage `json:"usage"`
			} `json:"chunk"`
		} `json:"stream"`
	} `json:"data"`
}

var dshFilename = regexp.MustCompile(`^session(?:\.v([1-9][0-9]*))?\.jsonl(?:\.zstd)?$`)
var dshModelID = regexp.MustCompile(`^[A-Za-z0-9_.:/~-]{1,160}$`)

type dshLog struct {
	path    string
	version int
	mtime   time.Time
}

// Trade off scan latency against accuracy by looking at a bounded set of
// recent sessions and marking truncated coverage explicitly.
func listDSHLogs(root *os.Root) ([]dshLog, bool) {
	var logs []dshLog
	dirs := 0
	partial := false
	entries := func(dir string) []fs.DirEntry {
		f, err := root.Open(dir)
		if err != nil {
			partial = true
			return nil
		}
		defer f.Close()
		items, err := f.ReadDir(dshDirLimit + 1)
		if err != nil && err != io.EOF {
			partial = true
			return nil
		}
		if len(items) > dshDirLimit {
			items, partial = items[:dshDirLimit], true
		}
		return items
	}
	for _, project := range entries(".") {
		if !project.IsDir() {
			continue
		}
		for _, session := range entries(project.Name()) {
			if !session.IsDir() {
				continue
			}
			if dirs >= dshDirLimit {
				partial = true
				break
			}
			dirs++
			dir := filepath.Join(project.Name(), session.Name())
			var newest dshLog
			for _, entry := range entries(dir) {
				match := dshFilename.FindStringSubmatch(entry.Name())
				if match == nil || !entry.Type().IsRegular() {
					continue
				}
				version := 0
				if match[1] != "" {
					var err error
					if version, err = strconv.Atoi(match[1]); err != nil || version > 99 {
						partial = true
						continue
					}
				}
				info, err := entry.Info()
				if err != nil {
					partial = true
					continue
				}
				if newest.path == "" || version > newest.version || (version == newest.version && info.ModTime().After(newest.mtime)) {
					newest = dshLog{filepath.Join(dir, entry.Name()), version, info.ModTime()}
				}
			}
			if newest.path != "" {
				logs = append(logs, newest)
			}
		}
		if dirs >= dshDirLimit {
			break
		}
	}
	sort.Slice(logs, func(i, j int) bool { return logs[i].mtime.After(logs[j].mtime) })
	if len(logs) > dshSessionLimit {
		logs, partial = logs[:dshSessionLimit], true
	}
	return logs, partial
}

// sessionUsage follows the upstream TokenUsage projection's turn+step replacement
// slot, which is reset when the provider retries that step.
func sessionUsage(input io.Reader, generation int) (map[dshModel]DSHModelUsage, error) {
	lim := &io.LimitedReader{R: input, N: dshLogLimit + 1}
	scan := bufio.NewScanner(lim)
	scan.Buffer(make([]byte, 65536), dshLogLimit+1)
	if !scan.Scan() {
		return nil, fmt.Errorf("missing DSH header")
	}
	var header dshEvent
	if json.Unmarshal(scan.Bytes(), &header) != nil || header.Type != "session" || header.Version != generation {
		return nil, fmt.Errorf("invalid DSH session header")
	}
	model := dshModel{}
	totals := make(map[dshModel]DSHModelUsage)
	var prevModel dshModel
	var prev dshUsage
	prevTurn, prevStep := -1, -1
	update := func(m dshModel, u dshUsage, sign int64) {
		x := totals[m]
		x.Provider, x.Model = m.Provider, m.Model
		x.Attempts += int(sign)
		x.UncachedInput += sign * *u.In
		x.CacheRead += sign * u.Read
		x.CacheWrite += sign * u.Write
		x.Output += sign * *u.Out
		if x.Attempts > 0 {
			totals[m] = x
		} else {
			delete(totals, m)
		}
	}
	for scan.Scan() {
		// Unmarshal just the discriminator first: ignore tool output, hidden
		// reasoning and prompt contents entirely.
		var kind struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(scan.Bytes(), &kind) != nil {
			return nil, fmt.Errorf("invalid DSH event")
		}
		switch kind.Type {
		case "request/header", "assistant/message", "assistant/attempt", "llm/retry-started":
		default:
			continue
		}
		var event dshEvent
		if json.Unmarshal(scan.Bytes(), &event) != nil {
			continue
		}
		d := event.Data
		if kind.Type == "request/header" {
			model = d.Header.Config
			continue
		}
		if d.Turn == nil || d.Step == nil || *d.Turn < 0 || *d.Step < 0 {
			continue
		}
		sameSlot := *d.Turn == prevTurn && *d.Step == prevStep
		if kind.Type == "llm/retry-started" {
			if sameSlot {
				prevTurn, prevStep = -1, -1
			}
			continue
		}
		u := d.Usage
		if u == nil {
			for i := len(d.Stream) - 1; i >= 0; i-- {
				if chunk := d.Stream[i].Chunk; chunk.Type == "usage" && chunk.Usage != nil {
					u = chunk.Usage
					break
				}
			}
		}
		if u == nil || u.In == nil || u.Out == nil {
			continue
		}
		valid := true
		for _, n := range []int64{*u.In, *u.Out, u.Read, u.Write} {
			if n < 0 || n > 1<<40 {
				valid = false
			}
		}
		m := model
		if src := d.Message.Source; src.Kind == "model" && src.Provider != "" && src.Model != "" {
			m = src.dshModel
		}
		if !valid || !dshModelID.MatchString(m.Provider) || !dshModelID.MatchString(m.Model) {
			continue
		}
		if sameSlot {
			update(prevModel, prev, -1)
		}
		update(m, *u, 1)
		prevModel, prev, prevTurn, prevStep = m, *u, *d.Turn, *d.Step
	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	if lim.N == 0 {
		return nil, fmt.Errorf("DSH log exceeds limit")
	}
	return totals, nil
}

func readDSHLog(root *os.Root, log dshLog) (map[dshModel]DSHModelUsage, error) {
	f, err := root.Open(log.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || st.Size() > dshLogLimit {
		return nil, fmt.Errorf("DSH log exceeds limit or is not a regular file")
	}
	if strings.HasSuffix(log.path, ".zstd") {
		reader, err := zstd.NewReader(io.LimitReader(f, dshLogLimit+1),
			zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(32<<20))
		if err != nil {
			return nil, err
		}
		defer reader.Close()
		return sessionUsage(reader, log.version)
	}
	return sessionUsage(f, log.version)
}

func readDSHUsage(home string) *DSHUsage {
	root, err := os.OpenRoot(filepath.Join(home, "sessions"))
	if err != nil {
		return nil
	}
	defer root.Close()
	logs, partial := listDSHLogs(root)
	result := DSHUsage{Partial: partial, Models: []DSHModelUsage{}}
	merged := make(map[dshModel]DSHModelUsage)
	for _, log := range logs {
		m, err := readDSHLog(root, log)
		if err != nil {
			result.Partial = true
			continue
		}
		result.Sessions++
		for id, usage := range m {
			x := merged[id]
			x.Provider, x.Model = id.Provider, id.Model
			x.Attempts += usage.Attempts
			x.UncachedInput += usage.UncachedInput
			x.CacheRead += usage.CacheRead
			x.CacheWrite += usage.CacheWrite
			x.Output += usage.Output
			merged[id] = x
		}
	}
	for _, m := range merged {
		result.Models = append(result.Models, m)
	}
	sort.Slice(result.Models, func(i, j int) bool {
		a, b := result.Models[i], result.Models[j]
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		return a.Model < b.Model
	})
	return &result
}

// DSHWallet is a cache from the explicit OrbitRun bridge, not a token or a
// rate-limit window. Currencies and bonus balances must not be summed.
type DSHWallet struct {
	Version    int                `json:"version"`
	Source     string             `json:"source"`
	ObservedAt time.Time          `json:"observed_at"`
	Balances   []DSHWalletBalance `json:"balances"`
	Bonus      []DSHWalletBalance `json:"bonus_balances"`
	Stale      bool               `json:"stale"`
}

type DSHWalletBalance struct {
	Currency string `json:"currency"`
	Balance  string `json:"balance"`
}

var dshDecimal = regexp.MustCompile(`^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

func readDSHWallet(path string, now time.Time) *DSHWallet {
	snap, _ := inspectDSHWallet(path, now)
	return snap
}

// inspectDSHWallet reads only the explicitly selected snapshot and returns a closed,
// path-free diagnostic for the dashboard. It never requests an account or tokens.
func inspectDSHWallet(path string, now time.Time) (*DSHWallet, string) {
	if path == "" {
		return nil, "off"
	}
	if !localAbs(path) {
		return nil, "invalid"
	}
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, "missing"
	}
	if err != nil {
		return nil, "unreadable"
	}
	if !st.Mode().IsRegular() || st.Size() > 8192 {
		return nil, "invalid"
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, "unreadable"
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return nil, "invalid"
	}
	lim := &io.LimitedReader{R: file, N: 8193}
	decoder := json.NewDecoder(lim)
	decoder.DisallowUnknownFields()
	var snap DSHWallet
	if err := decoder.Decode(&snap); err != nil || decoder.Decode(new(any)) != io.EOF || lim.N == 0 ||
		snap.Version != 1 || snap.Source != "deepseek-harness-account" || snap.ObservedAt.IsZero() || snap.ObservedAt.After(now.Add(time.Minute)) ||
		snap.Balances == nil || snap.Bonus == nil {
		return nil, "invalid"
	}
	for _, group := range [][]DSHWalletBalance{snap.Balances, snap.Bonus} {
		if len(group) > 8 {
			return nil, "invalid"
		}
		for _, row := range group {
			if (row.Currency != "USD" && row.Currency != "CNY") || len(row.Balance) > 80 || !dshDecimal.MatchString(row.Balance) {
				return nil, "invalid"
			}
		}
	}
	snap.Stale = now.Sub(snap.ObservedAt) > 5*time.Minute
	if snap.Stale {
		return &snap, "stale"
	}
	if len(snap.Balances)+len(snap.Bonus) == 0 {
		return &snap, "empty"
	}
	return &snap, "ready"
}
