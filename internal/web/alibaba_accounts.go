package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

// AlibabaAccountReloader is called to hot-reload Alibaba agents after account CRUD.
type AlibabaAccountReloader interface {
	Reload()
}

// SetAlibabaTracker sets the Alibaba tracker for usage summary enrichment.
func (h *Handler) SetAlibabaTracker(t *tracker.AlibabaTracker) {
	h.alibabaTracker = t
}

// SetAlibabaAgentManager sets the Alibaba agent manager for hot-reload on account changes.
func (h *Handler) SetAlibabaAgentManager(m AlibabaAccountReloader) {
	h.alibabaAgentMgr = m
}

// alibabaRegionPattern bounds the region to what is safe to embed in the
// console URL path (for example ap-southeast-1).
var alibabaRegionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,31}$`)

// alibabaMaxCookieBytes bounds a pasted cookie export.
const alibabaMaxCookieBytes = 256 * 1024

// ── Account helpers ──

// parseAlibabaAccountID extracts the Alibaba account ID from query params and
// falls back to the first active account.
func (h *Handler) parseAlibabaAccountID(r *http.Request) int64 {
	if accountStr := r.URL.Query().Get("account"); accountStr != "" {
		if id, err := strconv.ParseInt(accountStr, 10, 64); err == nil && id > 0 {
			return id
		}
	}
	return h.defaultAlibabaAccountID()
}

// defaultAlibabaAccountID returns the first active Alibaba account that has
// cookies, or the first active account when none has cookies yet.
func (h *Handler) defaultAlibabaAccountID() int64 {
	if h.store == nil {
		return 0
	}
	accounts, err := h.store.QueryActiveProviderAccounts("alibaba")
	if err != nil || len(accounts) == 0 {
		return 0
	}
	for _, acc := range accounts {
		if alibabaAccountHasCookies(acc.Metadata) {
			return acc.ID
		}
	}
	return accounts[0].ID
}

// alibabaAccountMetadata is the JSON stored in provider_accounts.metadata.
type alibabaAccountMetadata struct {
	Cookies string `json:"cookies,omitempty"`
	Region  string `json:"region,omitempty"`
}

func parseAlibabaAccountMetadata(raw string) alibabaAccountMetadata {
	var meta alibabaAccountMetadata
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &meta); err != nil {
			// Do not use partially decoded credentials or expose the raw metadata.
			return alibabaAccountMetadata{}
		}
	}
	return meta
}

func alibabaAccountHasCookies(raw string) bool {
	return strings.TrimSpace(parseAlibabaAccountMetadata(raw).Cookies) != ""
}

// alibabaUsageAccounts returns current usage for all active Alibaba accounts.
func (h *Handler) alibabaUsageAccounts() []map[string]interface{} {
	usages, _ := h.alibabaUsageAccountsOK()
	accounts := make([]map[string]interface{}, 0, len(usages))
	for _, usage := range usages {
		accounts = append(accounts, usage.Usage)
	}
	return accounts
}

// alibabaUsageAccountsOK is alibabaUsageAccounts with an explicit enumeration
// outcome and the read outcome of each account's builder. enumerated is false
// only when the account list itself could not be read.
func (h *Handler) alibabaUsageAccountsOK() (accounts []menubarAccountUsage, enumerated bool) {
	if h.store == nil {
		return nil, true
	}

	rows, err := h.store.QueryActiveProviderAccounts("alibaba")
	if err != nil {
		h.logger.Error("failed to query Alibaba accounts", "error", err)
		return nil, false
	}

	// The migration seeds an empty "default" account for everyone. Hide it
	// while another account exists and it has neither cookies nor data, so a
	// UI-created account does not show next to a placeholder.
	if len(rows) > 1 {
		kept := make([]store.ProviderAccount, 0, len(rows))
		for _, acc := range rows {
			if acc.Name == "default" && !alibabaAccountHasCookies(acc.Metadata) {
				if latest, qErr := h.store.QueryLatestAlibaba(acc.ID); qErr == nil && latest == nil {
					continue
				}
			}
			kept = append(kept, acc)
		}
		if len(kept) > 0 {
			rows = kept
		}
	}

	accounts = make([]menubarAccountUsage, 0, len(rows))
	for _, acc := range rows {
		usage, readOK, hasData := h.buildAlibabaCurrentOK(acc.ID)
		usage["accountId"] = acc.ID
		usage["accountName"] = acc.Name
		usage["id"] = acc.ID
		usage["name"] = acc.Name
		accounts = append(accounts, menubarAccountUsage{Usage: usage, ReadOK: readOK, HasData: hasData})
	}
	return accounts, true
}

func alibabaUsageAccountID(usage map[string]interface{}) int64 {
	if usage == nil {
		return 0
	}
	switch v := usage["accountId"].(type) {
	case int64:
		if v > 0 {
			return v
		}
	case int:
		if v > 0 {
			return int64(v)
		}
	case float64:
		if v > 0 {
			return int64(v)
		}
	}
	return 0
}

func alibabaUsageAccountName(usage map[string]interface{}) string {
	if usage == nil {
		return ""
	}
	name, _ := usage["accountName"].(string)
	return name
}

func alibabaAccountTelemetryEnabled(visibility map[string]interface{}, accountID int64) bool {
	accountKey := fmt.Sprintf("alibaba:%d", accountID)
	if polling, exists := providerPollingValue(visibility[accountKey]); exists {
		return polling
	}
	return providerTelemetryEnabled(visibility, "alibaba")
}

// markAlibabaConfigured flags the provider as enabled after an account with
// cookies is saved, so the dashboard shows it without a restart.
func (h *Handler) markAlibabaConfigured() {
	if h.config == nil {
		return
	}
	h.config.WithWrite(func() {
		if !h.config.AlibabaDisabled && !h.config.AlibabaEnabled {
			h.config.AlibabaEnabled = true
		}
	})
}

// ── Account CRUD ──

// AlibabaAccounts handles Alibaba account management.
// GET    /api/alibaba/accounts        - list all accounts
// POST   /api/alibaba/accounts        - create account (body: {name, cookies, region})
// PUT    /api/alibaba/accounts?id=N   - update account (body: {name?, cookies?, region?, restore?})
// DELETE /api/alibaba/accounts?id=N   - soft-delete account
func (h *Handler) AlibabaAccounts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.alibabaAccountsList(w, r)
	case http.MethodPost:
		h.alibabaAccountCreate(w, r)
	case http.MethodPut:
		h.alibabaAccountUpdate(w, r)
	case http.MethodDelete:
		h.alibabaAccountDelete(w, r)
	default:
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) alibabaAccountsList(w http.ResponseWriter, _ *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": []interface{}{}})
		return
	}
	accounts, err := h.store.QueryProviderAccounts("alibaba")
	if err != nil {
		h.logger.Error("failed to query Alibaba accounts", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query accounts")
		return
	}
	result := make([]map[string]interface{}, 0, len(accounts))
	for _, acc := range accounts {
		meta := parseAlibabaAccountMetadata(acc.Metadata)
		// The cookies are never returned; only whether they are set.
		entry := map[string]interface{}{
			"id":         acc.ID,
			"name":       acc.Name,
			"createdAt":  acc.CreatedAt.Format(time.RFC3339),
			"hasCookies": strings.TrimSpace(meta.Cookies) != "",
		}
		if meta.Region != "" {
			entry["region"] = meta.Region
		}
		if acc.DeletedAt != nil {
			entry["deletedAt"] = acc.DeletedAt.Format(time.RFC3339)
		}
		result = append(result, entry)
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": result})
}

// normalizeAlibabaCookiesInput validates pasted cookies and returns the value
// to store. Netscape exports are filtered to the Alibaba domains first, so a
// full browser export never lands in the plaintext metadata with cookies for
// unrelated sites. Cookie-header pastes are normalised through
// ParseAlibabaCookies so a leading "Cookie:" prefix is stripped.
func normalizeAlibabaCookiesInput(raw string) (string, string) {
	if len(raw) > alibabaMaxCookieBytes {
		return "", "cookies are too large"
	}
	raw = strings.TrimSpace(raw)
	filtered, err := api.FilterAlibabaCookies(raw)
	if err != nil {
		return "", "no cookies found: paste a Cookie header or a Netscape cookies.txt export with Alibaba console cookies"
	}
	parsed := api.ParseAlibabaCookies(filtered)
	if parsed == "" {
		return "", "no cookies found: paste a Cookie header or a Netscape cookies.txt export with Alibaba console cookies"
	}
	if api.AlibabaCookiesAreNetscape(filtered) {
		return filtered, ""
	}
	return parsed, ""
}

func (h *Handler) alibabaAccountCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		Cookies string `json:"cookies"`
		Region  string `json:"region"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*alibabaMaxCookieBytes)).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		respondError(w, http.StatusBadRequest, "account name is required")
		return
	}
	if !validProfileName.MatchString(req.Name) {
		respondError(w, http.StatusBadRequest, "invalid account name: use only letters, numbers, hyphens, and underscores")
		return
	}
	req.Region = strings.TrimSpace(req.Region)
	if req.Region != "" && !alibabaRegionPattern.MatchString(req.Region) {
		respondError(w, http.StatusBadRequest, "invalid region")
		return
	}
	meta := alibabaAccountMetadata{Region: req.Region}
	if strings.TrimSpace(req.Cookies) != "" {
		cookies, msg := normalizeAlibabaCookiesInput(req.Cookies)
		if msg != "" {
			respondError(w, http.StatusBadRequest, msg)
			return
		}
		meta.Cookies = cookies
	}
	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	acc, err := h.store.CreateOrRestoreProviderAccount("alibaba", req.Name)
	if err != nil {
		h.logger.Error("failed to create Alibaba account", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to create account")
		return
	}

	if meta.Cookies != "" || meta.Region != "" {
		metaJSON, encoded := h.encodeForStorage(w, meta)
		if !encoded {
			return
		}
		if err := h.store.UpdateProviderAccountMetadata(acc.ID, string(metaJSON)); err != nil {
			h.logger.Error("failed to update Alibaba account metadata", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to save account")
			return
		}
	}
	if meta.Cookies != "" {
		h.markAlibabaConfigured()
	}

	if h.alibabaAgentMgr != nil {
		h.alibabaAgentMgr.Reload()
	}
	h.invalidateMenubarSnapshot()

	respondJSON(w, http.StatusCreated, map[string]interface{}{
		"message": "account created",
		"id":      acc.ID,
		"name":    req.Name,
	})
}

func (h *Handler) alibabaAccountUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		respondError(w, http.StatusBadRequest, "valid account id is required")
		return
	}

	var req struct {
		Name    *string `json:"name"`
		Cookies *string `json:"cookies"`
		Region  *string `json:"region"`
		Restore *bool   `json:"restore"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*alibabaMaxCookieBytes)).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	acc, err := h.store.GetProviderAccountByID(id)
	if err != nil || acc == nil || acc.Provider != "alibaba" {
		respondError(w, http.StatusNotFound, "account not found")
		return
	}

	// Validate everything before the first write so a bad field never leaves
	// the account half updated.
	meta := parseAlibabaAccountMetadata(acc.Metadata)
	metaChanged := false
	if req.Cookies != nil && strings.TrimSpace(*req.Cookies) != "" {
		cookies, msg := normalizeAlibabaCookiesInput(*req.Cookies)
		if msg != "" {
			respondError(w, http.StatusBadRequest, msg)
			return
		}
		meta.Cookies = cookies
		metaChanged = true
	}
	if req.Region != nil {
		region := strings.TrimSpace(*req.Region)
		if region != "" && !alibabaRegionPattern.MatchString(region) {
			respondError(w, http.StatusBadRequest, "invalid region")
			return
		}
		meta.Region = region
		metaChanged = true
	}
	newName := ""
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		newName = strings.TrimSpace(*req.Name)
		if !validProfileName.MatchString(newName) {
			respondError(w, http.StatusBadRequest, "invalid account name")
			return
		}
	}

	if req.Restore != nil && *req.Restore {
		if err := h.store.UndeleteProviderAccountByID(id); err != nil {
			h.logger.Error("failed to restore Alibaba account", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to restore account")
			return
		}
	}
	if newName != "" {
		if err := h.store.RenameProviderAccount(id, newName); err != nil {
			h.logger.Error("failed to rename Alibaba account", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to rename account")
			return
		}
	}
	if metaChanged {
		metaJSON, encoded := h.encodeForStorage(w, meta)
		if !encoded {
			return
		}
		if err := h.store.UpdateProviderAccountMetadata(id, string(metaJSON)); err != nil {
			h.logger.Error("failed to update Alibaba account metadata", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to update account")
			return
		}
	}
	if meta.Cookies != "" {
		h.markAlibabaConfigured()
	}

	if h.alibabaAgentMgr != nil {
		h.alibabaAgentMgr.Reload()
	}
	h.invalidateMenubarSnapshot()

	respondJSON(w, http.StatusOK, map[string]interface{}{"message": "account updated", "id": id})
}

func (h *Handler) alibabaAccountDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		respondError(w, http.StatusBadRequest, "valid account id is required")
		return
	}
	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	acc, err := h.store.GetProviderAccountByID(id)
	if err != nil || acc == nil || acc.Provider != "alibaba" {
		respondError(w, http.StatusNotFound, "account not found")
		return
	}

	if err := h.store.MarkProviderAccountDeletedByID(id); err != nil {
		h.logger.Error("failed to delete Alibaba account", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to delete account")
		return
	}

	if h.alibabaAgentMgr != nil {
		h.alibabaAgentMgr.Reload()
	}
	h.invalidateMenubarSnapshot()

	respondJSON(w, http.StatusOK, map[string]interface{}{"message": "account deleted", "id": id})
}

// AlibabaAccountsUsage returns current usage for all active Alibaba accounts.
func (h *Handler) AlibabaAccountsUsage(w http.ResponseWriter, _ *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": []interface{}{}})
		return
	}
	usages, enumerated := h.alibabaUsageAccountsOK()
	result := make([]map[string]interface{}, 0, len(usages))
	if enumerated {
		for _, usage := range usages {
			result = append(result, usage.Usage)
		}
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": result})
}
