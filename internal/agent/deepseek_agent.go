package agent

import (
	"context"
	"log/slog"
	"time"

	"errors"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/notify"
	"github.com/onllm-dev/onwatch/v2/internal/retry"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

// DeepSeekAgent manages the background polling loop for DeepSeek usage tracking.
type DeepSeekAgent struct {
	client       *api.DeepSeekClient
	store        *store.Store
	tracker      *tracker.DeepSeekTracker
	interval     time.Duration
	logger       *slog.Logger
	sm           *SessionManager
	notifier     *notify.NotificationEngine
	pollingCheck func() bool
	gate         *retry.Gate
}

// SetPollingCheck sets a function that is called before each poll.
func (a *DeepSeekAgent) SetPollingCheck(fn func() bool) {
	a.pollingCheck = fn
}

// SetNotifier sets the notification engine for sending alerts.
func (a *DeepSeekAgent) SetNotifier(n *notify.NotificationEngine) {
	a.notifier = n
}

// NewDeepSeekAgent creates a new DeepSeekAgent with the given dependencies.
func NewDeepSeekAgent(client *api.DeepSeekClient, store *store.Store, tr *tracker.DeepSeekTracker, interval time.Duration, logger *slog.Logger, sm *SessionManager) *DeepSeekAgent {
	if logger == nil {
		logger = slog.Default()
	}
	return &DeepSeekAgent{
		client:   client,
		store:    store,
		tracker:  tr,
		interval: interval,
		logger:   logger,
		sm:       sm,
		gate:     retry.NewGate(retry.DefaultPolicy()),
	}
}

// Run starts the DeepSeek agent's polling loop.
func (a *DeepSeekAgent) Run(ctx context.Context) error {
	a.logger.Info("DeepSeek agent started", "interval", a.interval)

	defer func() {
		if a.sm != nil {
			a.sm.Close()
		}
		a.logger.Info("DeepSeek agent stopped")
	}()

	a.poll(ctx)

	ticker := time.NewTicker(a.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			a.poll(ctx)
		case <-ctx.Done():
			return nil
		}
	}
}

// poll performs a single DeepSeek poll cycle.
func (a *DeepSeekAgent) poll(ctx context.Context) {
	if a.pollingCheck != nil && !a.pollingCheck() {
		return // polling disabled for this provider
	}
	now := time.Now()
	if a.gate != nil && !a.gate.Allow(now) {
		a.logger.Debug("DeepSeek poll skipped during backoff", "failure_class", a.gate.LastClass().String())
		return
	}

	resp, err := a.client.FetchBalance(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		delay, class := a.notePollFailure(now, err)
		a.logger.Error("Failed to fetch DeepSeek balance", "error", err, "retry_in", delay.String(), "failure_class", class.String())
		pollFailed("deepseek", "", err)
		return
	}
	a.notePollSuccess()

	if resp.OfficialWallet {
		w := agents.Wallet{Source: "deepseek_api", ObservedAt: time.Now().UTC()}
		for _, b := range resp.BalanceInfos {
			row := agents.WalletAmount{Currency: b.Currency, Available: agents.Money(b.TotalBalance), Cash: agents.Money(b.ToppedUpBalance), Bonus: agents.Money(b.GrantedBalance)}
			if (row.Currency == "CNY" || row.Currency == "USD") && (row.Available != nil || row.Cash != nil || row.Bonus != nil) {
				w.Amounts = append(w.Amounts, row)
			}
		}
		if err := agents.WriteWallet(a.store, "deepseek", w); err != nil {
			a.logger.Warn("could not store DeepSeek wallet")
		}
	} else {
		_ = a.store.SetSetting(agents.WalletKey("deepseek"), "")
	}
	if !resp.IsAvailable {
		a.logger.Info("DeepSeek service is currently not available")
		return
	}

	now = time.Now().UTC()
	snapshot := resp.ToSnapshot(now)

	if _, err := a.store.InsertDeepSeekSnapshot(snapshot); err != nil {
		a.logger.Error("Failed to insert DeepSeek snapshot", "error", err)
		return
	}

	if a.tracker != nil {
		if err := a.tracker.Process(snapshot); err != nil {
			a.logger.Error("DeepSeek tracker processing failed", "error", err)
		}
	}
	// Published after the write, so listeners (the dashboard response cache,
	// the menubar prebuild) see the new snapshot.
	pollSucceeded("deepseek", "")

	// Report to session manager for usage-based session detection
	// Inverting for balance: smaller balance means usage
	if a.sm != nil {
		a.sm.ReportPoll([]float64{
			-snapshot.TotalBalance,
		})
	}

	a.logger.Info("DeepSeek poll complete",
		"total_balance", snapshot.TotalBalance,
		"currency", snapshot.Currency,
	)
}

func classifyDeepSeek(err error) retry.Class {
	switch {
	case errors.Is(err, api.ErrDeepSeekUnauthorized):
		return retry.ClassAuth
	case errors.Is(err, api.ErrDeepSeekInvalidResponse):
		return retry.ClassFatal
	default:
		return retry.ClassRetryable
	}
}

func (a *DeepSeekAgent) notePollFailure(now time.Time, err error) (time.Duration, retry.Class) {
	if a.gate == nil {
		a.gate = retry.NewGate(retry.DefaultPolicy())
	}
	return a.gate.Failure(now, classifyDeepSeek(err))
}

func (a *DeepSeekAgent) notePollSuccess() {
	if a.gate == nil {
		return
	}
	a.gate.Success()
}

func (a *DeepSeekAgent) pollAllowed(now time.Time) bool {
	if a.gate == nil {
		return true
	}
	return a.gate.Allow(now)
}
