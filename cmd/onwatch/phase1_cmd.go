package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/backup"
	"github.com/onllm-dev/onwatch/v2/internal/doctor"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
	"github.com/onllm-dev/onwatch/v2/internal/sounding"
	"github.com/onllm-dev/onwatch/v2/internal/soundingui"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/vault"
)

func runPhase1(args []string) error {
	if len(args) == 0 {
		return errors.New("missing command")
	}
	switch args[0] {
	case "doctor":
		return runDoctor(args[1:])
	case "sounding":
		return runSounding(args[1:])
	case "agents":
		return runAgents(args[1:])
	case "handoff":
		return runHandoff(args[1:])
	case "vault":
		return runVault(args[1:])
	case "backup":
		return runBackup(args[1:])
	case "restore":
		return runRestore(args[1:])
	case "queue":
		return runQueue(args[1:])
	case "price":
		return runPrice(args[1:])
	default:
		return fmt.Errorf("unknown command %s", args[0])
	}
}

func runDoctor(args []string) error {
	data := flagValue(args, "--data")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		data = filepath.Join(home, ".onwatch", "data")
	}
	envFile := flagValue(args, "--env")
	report, err := doctor.Check(data, envFile)
	if err != nil {
		return err
	}
	fmt.Print(doctor.Format(report))
	if !report.Ready {
		return errors.New("doctor: data directory is not ready")
	}
	return nil
}

func runSounding(args []string) error {
	if len(args) == 0 || args[0] == "--help" {
		fmt.Println("usage: onwatch sounding fit [--samples file.json | --db path --provider anthropic|codex --quota name] --task-cost N [--reset RFC3339] [--account id]")
		fmt.Println("       onwatch sounding predict --history file.json --platform id --account alias --model id --task-type name --window name [--as-of RFC3339]")
		fmt.Println("       onwatch sounding preview [--listen 127.0.0.1:8770]")
		fmt.Println("       onwatch sounding agents [--db path] [--task-cost N]")
		return nil
	}
	switch args[0] {
	case "preview":
		addr := flagValue(args, "--listen")
		if addr == "" {
			addr = "127.0.0.1:8770"
		}
		return serveSoundingPreview(addr)
	case "fit":
		return runSoundingFit(args[1:])
	case "predict":
		return runSoundingPredict(args[1:], os.Stdout, time.Now().UTC())
	case "wait":
		return runSoundingWait(args[1:])
	case "now":
		return runSoundingNow(args[1:])
	case "agents":
		return runAgents(args[1:])
	default:
		return fmt.Errorf("unknown sounding command %s", args[0])
	}
}

func serveSoundingPreview(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return errors.New("sounding preview listens on a loopback address only")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	fmt.Printf("sounding preview: http://%s/\n", ln.Addr())
	fmt.Println("The built-in series is an example, not a live quota.")
	return http.Serve(ln, soundingui.Handler())
}

func runSoundingFit(args []string) error {
	costText := flagValue(args, "--task-cost")
	if costText == "" {
		return errors.New("sounding fit: --task-cost is required")
	}
	cost, err := strconv.ParseFloat(costText, 64)
	if err != nil {
		return fmt.Errorf("sounding fit: task cost: %w", err)
	}
	var reset time.Time
	if text := flagValue(args, "--reset"); text != "" {
		reset, err = time.Parse(time.RFC3339, text)
		if err != nil {
			return fmt.Errorf("sounding fit: reset: %w", err)
		}
	}
	var samples []sounding.Sample
	if path := flagValue(args, "--samples"); path != "" {
		samples, fileReset, err := readSampleFile(path)
		if err != nil {
			return err
		}
		if reset.IsZero() {
			reset = fileReset
		}
		result := sounding.Fit(samples, cost, time.Now().UTC(), reset)
		return printJSON(result)
	}
	dbPath := flagValue(args, "--db")
	provider := flagValue(args, "--provider")
	quota := flagValue(args, "--quota")
	if dbPath == "" || provider == "" || quota == "" {
		return errors.New("sounding fit: provide --samples or --db, --provider and --quota")
	}
	account := int64(-1)
	if text := flagValue(args, "--account"); text != "" {
		account, err = strconv.ParseInt(text, 10, 64)
		if err != nil {
			return err
		}
	}
	db, err := store.New(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	points, err := db.QuotaHistory(provider, quota, account, 500)
	if err != nil {
		if errors.Is(err, store.ErrHistoryUnsupported) {
			fmt.Fprintf(os.Stderr, "quota history for %s is not mapped; the verdict is unavailable rather than estimated\n", provider)
		}
		return err
	}
	if account < 0 {
		ids := map[int64]struct{}{}
		for _, p := range points {
			ids[p.AccountID] = struct{}{}
		}
		if len(ids) > 1 {
			return fmt.Errorf("sounding fit: history has %d accounts; pass --account", len(ids))
		}
	}
	if len(points) == 0 {
		return printJSON(sounding.Result{Verdict: sounding.VerdictInsufficient, Reason: "the local database has no samples for this quota", Method: sounding.MethodOLS})
	}
	samples = make([]sounding.Sample, len(points))
	for i, p := range points {
		limit := 1.0
		if p.Utilization > 1.5 {
			limit = 100
		}
		samples[i] = sounding.Sample{At: p.At, Used: p.Utilization, Limit: limit}
		if reset.IsZero() && p.ResetKnown {
			reset = p.ResetsAt
		}
	}
	return printJSON(sounding.Fit(samples, cost, time.Now().UTC(), reset))
}

type sampleFile struct {
	ResetAt string            `json:"reset_at"`
	Samples []sampleFilePoint `json:"samples"`
}

type sampleFilePoint struct {
	At    string  `json:"at"`
	Used  float64 `json:"used"`
	Limit float64 `json:"limit"`
}

func readSampleFile(path string) ([]sounding.Sample, time.Time, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	var file sampleFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, time.Time{}, err
	}
	var reset time.Time
	if file.ResetAt != "" {
		reset, err = time.Parse(time.RFC3339, file.ResetAt)
		if err != nil {
			return nil, time.Time{}, err
		}
	}
	samples := make([]sounding.Sample, 0, len(file.Samples))
	for _, s := range file.Samples {
		at, err := time.Parse(time.RFC3339, s.At)
		if err != nil {
			return nil, time.Time{}, err
		}
		samples = append(samples, sounding.Sample{At: at, Used: s.Used, Limit: s.Limit})
	}
	return samples, reset, nil
}

func runHandoff(args []string) error {
	if len(args) == 0 {
		return errors.New("handoff: export, verify, brief, import, or relay")
	}
	switch args[0] {
	case "relay":
		return runHandoffRelay(args[1:])
	case "brief":
		dir := flagValue(args, "--in")
		if dir == "" {
			return errors.New("handoff brief: --in is required")
		}
		brief, err := handoff.Brief(dir, flagValue(args, "--to"))
		if err != nil {
			return err
		}
		fmt.Print(brief)
		return nil
	case "verify":
		dir := flagValue(args, "--in")
		if dir == "" {
			return errors.New("handoff verify: --in is required")
		}
		if err := handoff.Verify(dir); err != nil {
			return err
		}
		fmt.Println("handoff package verified")
		return nil
	case "import":
		return runHandoffImport(args[1:])
	case "export":
		task := flagValue(args, "--task")
		if taskFile := flagValue(args, "--task-file"); taskFile != "" {
			if task != "" {
				return errors.New("handoff export: use either --task or --task-file")
			}
			f, err := os.Open(taskFile)
			if err != nil {
				return err
			}
			raw, err := io.ReadAll(io.LimitReader(f, (64<<10)+1))
			_ = f.Close()
			if err != nil {
				return err
			}
			task = string(raw)
		}
		out := flagValue(args, "--out")
		if task == "" || out == "" {
			return errors.New("handoff export: --task or --task-file, and --out, are required")
		}
		var budget *handoff.Budget
		if path := flagValue(args, "--budget"); path != "" {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			budget = &handoff.Budget{Status: "attached", Raw: raw}
		}
		req := handoff.Request{Task: task, OutputDir: out, Budget: budget, Files: flagValues(args, "--file")}
		if err := handoff.Export(req); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", out)
		return nil
	default:
		return fmt.Errorf("unknown handoff command %s", args[0])
	}
}

func runVault(args []string) error {
	if len(args) == 0 {
		return errors.New("vault: put, get, delete, or backend")
	}
	dir := flagValue(args, "--dir")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(home, ".onwatch", "data", "vault")
	}
	store, err := vault.Open(dir)
	if err != nil {
		return err
	}
	switch args[0] {
	case "backend":
		fmt.Println(store.Name())
		return nil
	case "put":
		name := positional(args, 1)
		if name == "" {
			return errors.New("vault put: account name is required")
		}
		secret, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		value := strings.TrimRight(string(secret), "\r\n")
		if err := store.Put(name, value); err != nil {
			return err
		}
		fmt.Printf("stored %s in %s\n", name, store.Name())
		return nil
	case "get":
		name := positional(args, 1)
		value, err := store.Get(name)
		if err != nil {
			return err
		}
		fmt.Println(value)
		return nil
	case "delete":
		name := positional(args, 1)
		return store.Delete(name)
	default:
		return fmt.Errorf("unknown vault command %s", args[0])
	}
}

func runBackup(args []string) error {
	src := flagValue(args, "--db")
	dest := flagValue(args, "--out")
	if src == "" || dest == "" {
		return errors.New("backup: --db and --out are required")
	}
	if err := backup.Backup(context.Background(), src, dest); err != nil {
		return err
	}
	fmt.Printf("backed up to %s\n", dest)
	return nil
}

func runRestore(args []string) error {
	src := flagValue(args, "--from")
	dest := flagValue(args, "--db")
	if src == "" || dest == "" {
		return errors.New("restore: --from and --db are required")
	}
	pid := 0
	if text := flagValue(args, "--pid"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil {
			return err
		}
		pid = n
	}
	if err := backup.Restore(context.Background(), src, dest, processAlive, pid); err != nil {
		return err
	}
	fmt.Printf("restored %s\n", dest)
	return nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func flagValue(args []string, name string) string {
	for i, arg := range args {
		if arg == name && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(arg, name+"=") {
			return strings.TrimPrefix(arg, name+"=")
		}
	}
	return ""
}

func flagValues(args []string, name string) []string {
	var out []string
	for i, arg := range args {
		if arg == name && i+1 < len(args) {
			out = append(out, args[i+1])
		}
	}
	return out
}

func positional(args []string, n int) string {
	count := 0
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "--") {
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
			}
			continue
		}
		if count == n {
			return args[i]
		}
		count++
	}
	return ""
}
