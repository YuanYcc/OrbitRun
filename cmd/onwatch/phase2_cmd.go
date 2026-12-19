package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
	"github.com/onllm-dev/onwatch/v2/internal/i18n"
	"github.com/onllm-dev/onwatch/v2/internal/pricing"
	"github.com/onllm-dev/onwatch/v2/internal/queue"
	"github.com/onllm-dev/onwatch/v2/internal/sounding"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func runSoundingWait(args []string) error {
	resetText := flagValue(args, "--reset")
	if resetText == "" {
		return fmt.Errorf("%s", i18n.T("cli.err.soundingWaitReset"))
	}
	reset, err := time.Parse(time.RFC3339, resetText)
	if err != nil {
		return err
	}
	mode := flagValue(args, "--mode")
	if mode == "" {
		mode = queue.ModeManual
	}
	minRemaining := 0.95
	if text := flagValue(args, "--min-remaining"); text != "" {
		minRemaining, err = strconv.ParseFloat(text, 64)
		if err != nil {
			return err
		}
	}
	forecast := sounding.Result{Verdict: sounding.VerdictUnknownReset, Reason: "no local samples were supplied"}
	if path := flagValue(args, "--samples"); path != "" {
		samples, fileReset, err := readSampleFile(path)
		if err != nil {
			return err
		}
		if reset.IsZero() {
			reset = fileReset
		}
		cost := 0.0
		if text := flagValue(args, "--task-cost"); text != "" {
			cost, err = strconv.ParseFloat(text, 64)
			if err != nil {
				return err
			}
		}
		forecast = sounding.Fit(samples, cost, time.Now().UTC(), reset)
		if taskType := flagValue(args, "--task-type"); taskType != "" {
			forecast, err = sounding.Annotate(forecast, taskType)
			if err != nil {
				return err
			}
		}
	}
	now := time.Now().UTC()
	if now.Before(reset) && mode != queue.ModeManual {
		fmt.Printf("waiting until %s\n", reset.Format(time.RFC3339))
		time.Sleep(reset.Sub(now))
		now = time.Now().UTC()
	}
	job := queue.Job{
		Mode:         mode,
		Authorized:   flagPresent(args, "--authorize"),
		ResetsAt:     reset,
		MinRemaining: minRemaining,
		Command:      flagValues(args, "--command"),
		Project:      flagValue(args, "--project"),
		TaskType:     flagValue(args, "--task-type"),
	}
	job = queue.Decide(job, forecast, now)
	ran, err := queue.Run(job, now)
	if err != nil {
		fmt.Printf("status: %s\nreason: %s\n", ran.Status, ran.Reason)
		return err
	}
	fmt.Printf("status: %s\nreason: %s\nconfidence: %s\nsamples: %d\n", ran.Status, ran.Reason, forecast.Confidence, forecast.UsedSamples)
	return nil
}

func runHandoffImport(args []string) error {
	pkg := flagValue(args, "--in")
	repo := flagValue(args, "--repo")
	if pkg == "" || repo == "" {
		return fmt.Errorf("%s", i18n.T("cli.err.handoffImport"))
	}
	cp, err := handoff.Import(pkg, repo)
	if err != nil {
		return err
	}
	fmt.Printf("worktree: %s\ncopied: %d\nconflicts: %d\n", cp.Worktree, len(cp.Copied), len(cp.Conflicts))
	if len(cp.Conflicts) > 0 {
		return fmt.Errorf("%s", i18n.T("cli.err.handoffConflicts"))
	}
	return nil
}

func runQueue(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", i18n.T("cli.err.queueUsage"))
	}
	path := flagValue(args, "--file")
	if path == "" {
		return fmt.Errorf("%s", i18n.T("cli.err.queueFile"))
	}
	switch args[0] {
	case "show":
		f, err := queue.Load(path)
		if err != nil {
			return err
		}
		return printJSON(f)
	case "add":
		var err error
		priority := 0
		if text := flagValue(args, "--priority"); text != "" {
			priority, err = strconv.Atoi(text)
			if err != nil {
				return err
			}
		}
		reserved := 0.0
		if text := flagValue(args, "--reserved"); text != "" {
			reserved, err = strconv.ParseFloat(text, 64)
			if err != nil {
				return err
			}
		}
		if math.IsNaN(reserved) || reserved < 0 || reserved > 1 {
			return fmt.Errorf("queue add: --reserved must be a fraction from 0 to 1")
		}
		reset, err := time.Parse(time.RFC3339, flagValue(args, "--reset"))
		if err != nil {
			return fmt.Errorf("queue add: --reset is required: %w", err)
		}
		mode := flagValue(args, "--mode")
		if mode == "" {
			mode = queue.ModeManual
		}
		minRemaining, err := parseMinRemaining(args)
		if err != nil {
			return err
		}
		job := queue.Job{
			ID:           flagValue(args, "--id"),
			Project:      flagValue(args, "--project"),
			TaskType:     flagValue(args, "--task-type"),
			Command:      flagValues(args, "--command"),
			ResetsAt:     reset,
			Mode:         mode,
			Authorized:   flagPresent(args, "--authorize"),
			Priority:     priority,
			Reserved:     reserved,
			MinRemaining: minRemaining,
			Status:       queue.StatusWaiting,
		}
		_, err = queue.Update(context.Background(), path, func(f *queue.File) (bool, error) {
			if job.ID == "" {
				job.ID = f.NextID()
			}
			for _, existing := range f.Jobs {
				if existing.ID == job.ID {
					return false, fmt.Errorf("queue: duplicate job ID")
				}
			}
			f.Jobs = append(f.Jobs, job)
			return true, nil
		})
		if err != nil {
			return err
		}
		fmt.Printf("added %s\n", job.ID)
		return nil
	case "decide":
		var err error
		limit := 1.0
		if text := flagValue(args, "--limit"); text != "" {
			limit, err = strconv.ParseFloat(text, 64)
			if err != nil {
				return err
			}
		}
		if math.IsNaN(limit) || limit <= 0 || limit > 1 {
			return fmt.Errorf("queue decide: --limit must be a fraction greater than zero and at most 1")
		}
		forecast := sounding.Result{Verdict: sounding.VerdictFits, Limit: 1, RemainingNow: limit, Reason: "caller supplied the remaining window"}
		f, err := queue.Update(context.Background(), path, func(f *queue.File) (bool, error) {
			now := time.Now().UTC()
			for i := range f.Jobs {
				f.Jobs[i] = queue.Decide(f.Jobs[i], forecast, now)
			}
			f.Jobs = queue.AllocateWithBudgets(f.Jobs, limit, budgetCaps(f.Budgets))
			return true, nil
		})
		if err != nil {
			return err
		}
		return printJSON(f)
	default:
		return fmt.Errorf("%s %s", i18n.T("cli.err.queueUnknown"), args[0])
	}
}

func runSoundingNow(args []string) error {
	dbPath := flagValue(args, "--db")
	provider := flagValue(args, "--provider")
	if provider == "" {
		provider = "codex"
	}
	if dbPath == "" {
		return fmt.Errorf("%s", i18n.T("cli.err.soundingNowDb"))
	}
	db, err := store.New(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	quota := flagValue(args, "--quota")
	if quota == "" {
		names, err := db.QuotaNames(provider)
		if err != nil || len(names) == 0 {
			fmt.Printf("%s\n%s\n%s\nreason: %s\n", i18n.T("cli.out.resetUnknown"), i18n.T("cli.out.willUnknown"), i18n.T("cli.out.lastUnknown"), i18n.T("cli.out.noQuota"))
			return nil
		}
		quota = names[0]
	}
	points, err := db.QuotaHistory(provider, quota, -1, 50)
	if err != nil || len(points) == 0 {
		fmt.Printf("%s\n%s\n%s\nreason: %s\n", i18n.T("cli.out.resetUnknown"), i18n.T("cli.out.willUnknown"), i18n.T("cli.out.lastUnknown"), i18n.T("cli.out.noSamples"))
		return nil
	}
	last := points[len(points)-1]
	fmt.Printf("last updated: %s\n", last.At.UTC().Format(time.RFC3339))
	if !last.ResetKnown || !last.ResetsAt.After(time.Now()) {
		fmt.Printf("%s\n%s\nreason: %s\n", i18n.T("cli.out.resetUnknown"), i18n.T("cli.out.willUnknown"), i18n.T("cli.out.noFutureReset"))
		return nil
	}
	fmt.Printf("reset: %s (%s)\n", last.ResetsAt.UTC().Format(time.RFC3339), last.ResetsAt.Sub(time.Now()).Round(time.Second))
	text := flagValue(args, "--task-cost")
	if text == "" {
		fmt.Printf("%s\nreason: %s\n", i18n.T("cli.out.willUnknown"), i18n.T("cli.out.noTask"))
		return nil
	}
	cost, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return err
	}
	samples := make([]sounding.Sample, len(points))
	for i, p := range points {
		limit := 1.0
		if p.Utilization > 1.5 {
			limit = 100
		}
		samples[i] = sounding.Sample{At: p.At, Used: p.Utilization, Limit: limit}
	}
	fit := sounding.Fit(samples, cost, time.Now().UTC(), last.ResetsAt)
	fit, _ = sounding.Annotate(fit, flagValue(args, "--task-type"))
	fmt.Printf("will it last: %s\nreason: %s\nconfidence: %s\nsamples: %d\n", fit.Verdict, fit.Reason, fit.Confidence, fit.UsedSamples)
	return nil
}

func runAgents(args []string) error {
	dbPath := flagValue(args, "--db")
	if dbPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dbPath = filepath.Join(home, ".onwatch", "data", "onwatch.db")
	}
	db, err := store.New(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	var taskCost *float64
	if text := flagValue(args, "--task-cost"); text != "" {
		v, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return err
		}
		taskCost = &v
	}
	home, _ := os.UserHomeDir()
	rows, err := agents.Monitor(home, os.Getenv, func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	}, agents.StoreReader{DB: db}, taskCost, time.Now().UTC())
	if err != nil {
		return err
	}
	for _, row := range rows {
		pct := "unknown"
		if row.RemainingPercent != nil {
			pct = fmt.Sprintf("%.0f%%", *row.RemainingPercent)
		}
		reset := "unknown"
		if row.SecondsRemaining != nil {
			reset = fmt.Sprintf("%ds", *row.SecondsRemaining)
		}
		updated := "unknown"
		if row.LastUpdated != "" {
			updated = row.LastUpdated
		}
		fmt.Printf("%s\t%s\tremaining %s\treset %s\tupdated %s\t%s\t%s\n", row.Name, row.Status, pct, reset, updated, row.Verdict, row.Reason)
	}
	return nil
}

func runPrice(args []string) error {
	model := flagValue(args, "--model")
	if model == "" {
		return fmt.Errorf("%s", i18n.T("cli.err.priceModel"))
	}
	n := func(name string) int64 {
		text := flagValue(args, name)
		if text == "" {
			return 0
		}
		v, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return 0
		}
		return v
	}
	est := pricing.Quote(pricing.Usage{
		Model:               model,
		UncachedInputTokens: n("--input"),
		OutputTokens:        n("--output"),
		CacheReadTokens:     n("--cache-read"),
		CacheWriteTokens:    n("--cache-write"),
	})
	return printJSON(est)
}

func parseMinRemaining(args []string) (float64, error) {
	text := flagValue(args, "--min-remaining")
	if text == "" {
		return 0.95, nil
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, fmt.Errorf("queue add: --min-remaining: %w", err)
	}
	if math.IsNaN(v) || v < 0 || v > 1 {
		return 0, fmt.Errorf("%s", i18n.T("cli.err.minRemaining"))
	}
	return v, nil
}

func budgetCaps(budgets []queue.ProjectBudget) map[string]float64 {
	if len(budgets) == 0 {
		return nil
	}
	out := make(map[string]float64, len(budgets))
	for _, b := range budgets {
		out[b.Project] = b.Reserved
	}
	return out
}

func flagPresent(args []string, name string) bool {
	for _, arg := range args {
		if arg == name {
			return true
		}
	}
	return false
}
