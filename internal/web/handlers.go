package web

import (
	"context"
	"html/template"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agent"
	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/dshmanaged"
	"github.com/onllm-dev/onwatch/v2/internal/menubar"
	"github.com/onllm-dev/onwatch/v2/internal/metrics"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
	"github.com/onllm-dev/onwatch/v2/internal/update"
)

// Notifier defines the interface for the notification engine.
// The concrete implementation lives in internal/notify.
type Notifier interface {
	Reload() error
	ConfigureSMTP() error
	ConfigurePush() error
	SendTestEmail() error
	SendTestPush() error
	TestSMTPDiag() (string, error)
	SetEncryptionKey(key string)
	GetVAPIDPublicKey() string
	ConfigureWebhook() error
	SendTestWebhook() error
}

// ProviderAgentController controls provider agent runtime lifecycle.
type ProviderAgentController interface {
	Start(key string) error
	Stop(key string)
	IsRunning(key string) bool
}

// ProviderStatus represents one provider's runtime/config status.
type ProviderStatus struct {
	Key              string `json:"key"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Configured       bool   `json:"configured"`
	AutoDetectable   bool   `json:"autoDetectable"`
	PollingEnabled   bool   `json:"pollingEnabled"`
	DashboardVisible bool   `json:"dashboardVisible"`
	IsPolling        bool   `json:"isPolling"`
}

// MiniMaxAccountReloader is called to hot-reload MiniMax agents after account CRUD.
type MiniMaxAccountReloader interface {
	Reload()
}

// CodexPauseReporter reports which Codex accounts are paused pending
// re-authentication, keyed by database account ID (issue #147).
type CodexPauseReporter interface {
	PausedAccounts() map[int64]agent.CodexPauseState
}

// Handler handles HTTP requests for the web dashboard
type Handler struct {
	platformMu     sync.Mutex // serializes visibility changes and live agent reconciliation
	dshManager     *dshmanaged.Manager
	dispatchNative nativeDispatchRegistry

	personalAwayWorkers sync.Map // locally owned runner lifetimes; never recovery authority

	reviewNative       crossReviewRegistry
	desktopUI          bool
	emimap             *desktopEMIMAP
	store              *store.Store
	zenmuxUsageMu      sync.Mutex
	zenmuxUsageLast    time.Time
	zenmuxUsageBusy    bool
	zenmuxUsageFetch   func(context.Context, string, api.ZenmuxUsageQuery) (*api.ZenmuxUsage, error)
	tracker            *tracker.Tracker
	zaiTracker         *tracker.ZaiTracker
	anthropicTracker   *tracker.AnthropicTracker
	copilotTracker     *tracker.CopilotTracker
	codexTracker       *tracker.CodexTracker
	antigravityTracker *tracker.AntigravityTracker
	minimaxTracker     *tracker.MiniMaxTracker
	geminiTracker      *tracker.GeminiTracker
	openrouterTracker  *tracker.OpenRouterTracker
	moonshotTracker    *tracker.MoonshotTracker
	deepseekTracker    *tracker.DeepSeekTracker
	cursorTracker      *tracker.CursorTracker
	grokTracker        *tracker.GrokTracker
	kimiTracker        *tracker.KimiTracker
	opencodeTracker    *tracker.OpenCodeTracker
	ollamaTracker      *tracker.OllamaTracker
	museTracker        *tracker.MuseTracker
	commandCodeTracker *tracker.CommandCodeTracker
	alibabaTracker     *tracker.AlibabaTracker
	updater            *update.Updater
	notifier           Notifier
	agentManager       ProviderAgentController
	minimaxAgentMgr    MiniMaxAccountReloader
	alibabaAgentMgr    AlibabaAccountReloader
	logger             *slog.Logger
	dashboardTmpl      *template.Template
	loginTmpl          *template.Template
	settingsTmpl       *template.Template
	sessions           *SessionStore
	config             *config.Config
	metrics            *metrics.Metrics
	version            string
	codexPauseReporter CodexPauseReporter
	codexRefresh       CodexRefresher
	// pollStatus is the agent-side last-poll-outcome registry (classes only,
	// never raw error text) used to explain stale menubar cards.
	pollStatus        *agent.PollStatusRegistry
	menubarSettingsMu sync.Mutex
	// menubarLastGood holds the last successfully built card per menubar card
	// ID (one entry per provider, or per account for Codex/MiniMax). When a
	// provider's storage read fails, the snapshot serves this card unchanged -
	// including its original updated_at_time - so a client's age keeps counting
	// up instead of the card vanishing or turning into a fake-fresh zero.
	// Bounded by the number of provider cards.
	menubarLastGoodMu sync.Mutex
	menubarLastGood   map[string]menubar.ProviderCard
	// menubarQuotas remembers the last-seen capture time of every quota that
	// has appeared on a card. A quota's time is used from the current payload
	// while it is present; the remembered value is used only when that quota
	// has disappeared from the payload (aged out of the builder's query
	// window). The entry is dropped once every quota is back, and after
	// menubarQuotaMemoryBound of continuous absence so a removed quota cannot
	// pin the card's age until restart. Bounded by the number of cards and
	// quotas and pruned with the last-good cache.
	menubarQuotas map[string]map[string]time.Time
	// menubarQuotaMissing records when a quota was first absent from a
	// payload, so a permanently removed quota stops pinning the card's age
	// after menubarQuotaMemoryBound. Pruned with the quota map.
	menubarQuotaMissing map[string]map[string]time.Time
	// menubarSnapshotData caches the last successfully built data so the
	// summary, tray-title and preferences endpoints can answer without
	// rebuilding roughly 60-90 SQL statements on every request. Only one build
	// runs at a time.
	menubarSnapshotMu    sync.Mutex
	menubarSnapshotData  menubarBuiltData
	menubarSnapshotAt    time.Time
	menubarSnapshotGen   uint64
	menubarSnapshotBuild *menubarSnapshotBuild
	menubarBuildMu       sync.Mutex
	// menubarLastSettings is the last settings read that succeeded. When a
	// later read fails, a snapshot can still be built from it (gap A) instead
	// of answering 500.
	menubarLastSettingsMu sync.Mutex
	menubarLastSettings   *menubar.Settings
	// Test and diagnostics hooks. Nil in production.
	menubarNow            func() time.Time
	menubarBuildHook      func(context.Context) (menubarBuiltData, error)
	menubarJoinHook       func()
	menubarAfterBuildHook func(*menubar.Snapshot, error)
	// menubarBuildAcquiredHook runs once a build goroutine has acquired
	// menubarBuildMu, with the generation the build was created for and whether
	// it is still current (runs queries) or already superseded (skips them). It
	// is called with menubarBuildMu held, so the hook must not block. Tests use
	// it to synchronise with the serialised build queue instead of relying on
	// mutex handoff order.
	menubarBuildAcquiredHook func(generation uint64, ran bool)
	// menubarBuildRegisteredHook runs when a build becomes the registered
	// in-flight build, before its goroutine has necessarily acquired the build
	// mutex. It is called with menubarSnapshotMu held, so the hook must not
	// block (a buffered channel send is fine). Tests use it to wait for an
	// exact generation to be registered.
	menubarBuildRegisteredHook func(generation uint64)
	// menubarProvidersBuildHook counts entries into the provider build, so a
	// test can prove the preferences endpoint never starts its own.
	menubarProvidersBuildHook func()
	menubarFreshFor           time.Duration
	menubarWaitFor            time.Duration
	menubarNoCacheFor         time.Duration
	// menubarLastBuildEnd is the unix-nano time the last build finished
	// (success or failure); background builds keep menubarMinRebuildGap apart.
	menubarLastBuildEnd atomic.Int64
	// menubarRebuildGapFor overrides menubarMinRebuildGap in tests; negative
	// disables it.
	menubarRebuildGapFor time.Duration
	// responses caches dashboard aggregate responses until the provider they
	// cover polls again (see response_cache.go).
	responses *responseCache
	// menubarLastRequest is the unix-nano time of the last menubar snapshot
	// request; background prebuilds run only while a client is active.
	menubarLastRequest atomic.Int64
	// menubarPrebuildPending coalesces poll-driven prebuilds.
	menubarPrebuildPending atomic.Bool
	smtpTestMu             sync.Mutex
	smtpTestLastSent       time.Time
	webhookTestMu          sync.Mutex
	webhookTestLastSent    time.Time
	pushTestMu             sync.Mutex
	pushTestLastSent       time.Time
	rateLimiter            *LoginRateLimiter // Per-IP rate limiting for login attempts
}

// NewHandler creates a new Handler instance
func NewHandler(store *store.Store, tracker *tracker.Tracker, logger *slog.Logger, sessions *SessionStore, cfg *config.Config, zaiTracker ...*tracker.ZaiTracker) *Handler {
	if logger == nil {
		logger = slog.Default()
	}

	// Parse dashboard template (layout + dashboard)
	dashboardTmpl, err := template.New("").Funcs(recoveryTemplateFuncs).Funcs(peakHoursTemplateFuncs).Funcs(assetTemplateFuncs).ParseFS(templatesFS, "templates/layout.html", "templates/dashboard.html", "templates/claude-manual.html", "templates/emimap-link.html")
	if err != nil {
		logger.Error("failed to parse dashboard template", "error", err)
		dashboardTmpl = template.New("empty")
	}

	// Parse login template (layout + login)
	loginTmpl, err := template.New("").Funcs(recoveryTemplateFuncs).Funcs(peakHoursTemplateFuncs).Funcs(assetTemplateFuncs).ParseFS(templatesFS, "templates/layout.html", "templates/login.html")
	if err != nil {
		logger.Error("failed to parse login template", "error", err)
		loginTmpl = template.New("empty")
	}

	// Parse settings template (layout + settings)
	settingsTmpl, err := template.New("").Funcs(recoveryTemplateFuncs).Funcs(peakHoursTemplateFuncs).Funcs(assetTemplateFuncs).ParseFS(templatesFS, "templates/layout.html", "templates/settings.html")
	if err != nil {
		logger.Error("failed to parse settings template", "error", err)
		settingsTmpl = template.New("empty")
	}

	h := &Handler{
		responses:     newResponseCache(),
		store:         store,
		tracker:       tracker,
		logger:        logger,
		dashboardTmpl: dashboardTmpl,
		loginTmpl:     loginTmpl,
		settingsTmpl:  settingsTmpl,
		sessions:      sessions,
		config:        cfg,
		metrics:       metrics.New(),
	}
	if len(zaiTracker) > 0 && zaiTracker[0] != nil {
		h.zaiTracker = zaiTracker[0]
	}
	return h
}

// SetVersion sets the version string for display in the dashboard and
// also publishes onwatch_build_info{version=v,...} so scrapers can pin
// alerts to a specific release.
func (h *Handler) SetVersion(v string) {
	h.version = v
	if h.metrics != nil {
		h.metrics.SetBuildInfo(v)
	}
}

// SetAnthropicTracker sets the Anthropic tracker for usage summary enrichment.
func (h *Handler) SetAnthropicTracker(t *tracker.AnthropicTracker) {
	h.anthropicTracker = t
}

// SetCopilotTracker sets the Copilot tracker for usage summary enrichment.
func (h *Handler) SetCopilotTracker(t *tracker.CopilotTracker) {
	h.copilotTracker = t
}

// SetCodexTracker sets the Codex tracker for usage summary enrichment.
func (h *Handler) SetCodexTracker(t *tracker.CodexTracker) {
	h.codexTracker = t
}

// SetAntigravityTracker sets the Antigravity tracker for usage summary enrichment.
func (h *Handler) SetAntigravityTracker(t *tracker.AntigravityTracker) {
	h.antigravityTracker = t
}

// SetMiniMaxTracker sets the MiniMax tracker for usage summary enrichment.
func (h *Handler) SetMiniMaxTracker(t *tracker.MiniMaxTracker) {
	h.minimaxTracker = t
}

// SetGeminiTracker sets the Gemini tracker for usage summary enrichment.
func (h *Handler) SetGeminiTracker(t *tracker.GeminiTracker) {
	h.geminiTracker = t
}

// SetOpenRouterTracker sets the OpenRouter tracker for usage summary enrichment.
func (h *Handler) SetOpenRouterTracker(t *tracker.OpenRouterTracker) {
	h.openrouterTracker = t
}

// SetMoonshotTracker sets the Moonshot tracker for usage summary enrichment.
func (h *Handler) SetMoonshotTracker(t *tracker.MoonshotTracker) {
	h.moonshotTracker = t
}

// SetDeepSeekTracker sets the DeepSeek tracker for usage summary enrichment.
func (h *Handler) SetDeepSeekTracker(t *tracker.DeepSeekTracker) {
	h.deepseekTracker = t
}

// SetCursorTracker sets the Cursor tracker for usage summary enrichment.
func (h *Handler) SetCursorTracker(t *tracker.CursorTracker) {
	h.cursorTracker = t
}

// SetGrokTracker sets the Grok tracker for usage summary enrichment.
func (h *Handler) SetGrokTracker(t *tracker.GrokTracker) {
	h.grokTracker = t
}

// SetAgentManager sets provider agent lifecycle controller.
func (h *Handler) SetAgentManager(m ProviderAgentController) {
	h.agentManager = m
}

// SetUpdater sets the updater for self-update functionality.
func (h *Handler) SetUpdater(u *update.Updater) {
	h.updater = u
}

// SetNotifier sets the notification engine for alert management.
func (h *Handler) SetNotifier(n Notifier) {
	h.notifier = n
}

// getBasePath returns the configured base path, or empty string if not configured.
func (h *Handler) getBasePath() string {
	if h.config != nil {
		return h.config.BasePath
	}
	return ""
}

func (h *Handler) experimental() bool {
	return h != nil && h.config != nil && h.config.Experimental
}

// getPollIntervalSec returns the poll interval in seconds, defaulting to 120 if not configured.
func (h *Handler) getPollIntervalSec() int {
	if h.config != nil && h.config.PollInterval > 0 {
		return int(h.config.PollInterval.Seconds())
	}
	return 120
}

// GetSessionStore returns the session store for token eviction.
func (h *Handler) GetSessionStore() *SessionStore {
	return h.sessions
}

// SetRateLimiter sets the login rate limiter for brute force protection.
func (h *Handler) SetRateLimiter(l *LoginRateLimiter) {
	h.rateLimiter = l
}

// SetMiniMaxAgentManager sets the MiniMax agent manager for hot-reload on account changes.
func (h *Handler) SetMiniMaxAgentManager(m MiniMaxAccountReloader) {
	h.minimaxAgentMgr = m
}

// SetCodexPauseReporter wires the Codex agent manager so /api/current can flag
// paused accounts that need re-authentication.
func (h *Handler) SetCodexPauseReporter(r CodexPauseReporter) {
	h.codexPauseReporter = r
}

// codexPauseState returns the pause state for an account, if any.
func (h *Handler) codexPauseState(accountID int64) (agent.CodexPauseState, bool) {
	if h.codexPauseReporter == nil {
		return agent.CodexPauseState{}, false
	}
	state, ok := h.codexPauseReporter.PausedAccounts()[accountID]
	return state, ok && state.Paused
}

func (h *Handler) triggerMenubarRefresh() {
	if h == nil {
		return
	}
	// The companion re-fetches the summary; make sure that fetch rebuilds
	// instead of serving the snapshot from before the change that triggered
	// this refresh.
	h.invalidateMenubarSnapshot()
	testMode := false
	if h.config != nil {
		testMode = h.config.TestMode
	}
	if err := menubar.TriggerRefresh(testMode); err != nil {
		h.logger.Debug("menubar refresh trigger failed", "error", err)
	}
}
