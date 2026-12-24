package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

const (
	minimaxSharedQuotaKey         = "coding_plan"
	minimaxSharedQuotaDisplayName = "Coding"
	minimaxInsightSampleLimit     = 20000
)

// parseMiniMaxAccountID extracts the MiniMax account ID from query params.
// Falls back to the default MiniMax account (looked up from provider_accounts) if not specified.
func (h *Handler) parseMiniMaxAccountID(r *http.Request) int64 {
	accountStr := r.URL.Query().Get("account")
	if accountStr != "" {
		if id, err := strconv.ParseInt(accountStr, 10, 64); err == nil && id > 0 {
			return id
		}
	}
	return h.defaultMiniMaxAccountID()
}

// defaultMiniMaxAccountID returns the provider_accounts.id for the default MiniMax account.
func (h *Handler) defaultMiniMaxAccountID() int64 {
	if h.store == nil {
		return 0
	}
	accounts, err := h.store.QueryActiveProviderAccounts("minimax")
	if err != nil || len(accounts) == 0 {
		return 0
	}
	return accounts[0].ID
}

// minimaxUsageAccounts returns current usage for all active MiniMax accounts.
// Mirrors codexUsageAccounts() pattern.
func (h *Handler) minimaxUsageAccounts() []map[string]interface{} {
	usages, _ := h.minimaxUsageAccountsOK()
	accounts := make([]map[string]interface{}, 0, len(usages))
	for _, usage := range usages {
		accounts = append(accounts, usage.Usage)
	}
	return accounts
}

// minimaxUsageAccountsOK is minimaxUsageAccounts with an explicit enumeration
// outcome and the read outcome of each account's builder. enumerated is false
// only when the account list itself could not be read; callers that cache
// per-account data must then keep their known accounts and prune nothing.
func (h *Handler) minimaxUsageAccountsOK() (accounts []menubarAccountUsage, enumerated bool) {
	if h.store == nil {
		return nil, true
	}

	rows, err := h.store.QueryActiveProviderAccounts("minimax")
	if err != nil {
		h.logger.Error("failed to query MiniMax accounts", "error", err)
		return nil, false
	}
	if len(rows) == 0 {
		defID := h.defaultMiniMaxAccountID()
		if defID > 0 {
			rows = []store.ProviderAccount{
				{ID: defID, Name: "default"},
			}
		}
	}

	accounts = make([]menubarAccountUsage, 0, len(rows))
	for _, acc := range rows {
		usage, readOK, hasData := h.buildMiniMaxCurrentOK(acc.ID)
		usage["accountId"] = acc.ID
		usage["accountName"] = acc.Name
		usage["id"] = acc.ID
		usage["name"] = acc.Name
		accounts = append(accounts, menubarAccountUsage{Usage: usage, ReadOK: readOK, HasData: hasData})
	}
	return accounts, true
}

func minimaxUsageAccountID(usage map[string]interface{}) int64 {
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

func minimaxUsageAccountName(usage map[string]interface{}) string {
	if usage == nil {
		return ""
	}
	name, _ := usage["accountName"].(string)
	return name
}

func minimaxAccountTelemetryEnabled(visibility map[string]interface{}, accountID int64) bool {
	accountKey := fmt.Sprintf("minimax:%d", accountID)
	if polling, exists := providerPollingValue(visibility[accountKey]); exists {
		return polling
	}
	return providerTelemetryEnabled(visibility, "minimax")
}

// MiniMaxAccounts handles MiniMax account management.
// GET    /api/minimax/accounts        - list all accounts
// POST   /api/minimax/accounts        - create account  (body: {name, api_key, region})
// PUT    /api/minimax/accounts?id=N   - update account  (body: {name?, api_key?, region?})
// DELETE /api/minimax/accounts?id=N   - soft-delete account
func (h *Handler) MiniMaxAccounts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.minimaxAccountsList(w, r)
	case http.MethodPost:
		h.minimaxAccountCreate(w, r)
	case http.MethodPut:
		h.minimaxAccountUpdate(w, r)
	case http.MethodDelete:
		h.minimaxAccountDelete(w, r)
	default:
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) minimaxAccountsList(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": []interface{}{}})
		return
	}
	accounts, err := h.store.QueryProviderAccounts("minimax")
	if err != nil {
		h.logger.Error("failed to query MiniMax accounts", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query accounts")
		return
	}
	result := make([]map[string]interface{}, 0, len(accounts))
	for _, acc := range accounts {
		entry := map[string]interface{}{
			"id":        acc.ID,
			"name":      acc.Name,
			"createdAt": acc.CreatedAt.Format(time.RFC3339),
			"hasKey":    strings.Contains(acc.Metadata, "api_key"),
		}
		// Parse region from metadata
		var meta map[string]interface{}
		if acc.Metadata != "" {
			if json.Unmarshal([]byte(acc.Metadata), &meta) == nil {
				if r, ok := meta["region"].(string); ok {
					entry["region"] = r
				}
			}
		}
		if acc.DeletedAt != nil {
			entry["deletedAt"] = acc.DeletedAt.Format(time.RFC3339)
		}
		result = append(result, entry)
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": result})
}

func (h *Handler) minimaxAccountCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		APIKey string `json:"api_key"`
		Region string `json:"region"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		respondError(w, http.StatusBadRequest, "account name is required")
		return
	}
	if !validProfileName.MatchString(req.Name) {
		respondError(w, http.StatusBadRequest, "invalid account name: use only letters, numbers, hyphens, and underscores")
		return
	}
	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	acc, err := h.store.CreateOrRestoreProviderAccount("minimax", req.Name)
	if err != nil {
		h.logger.Error("failed to create MiniMax account", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to create account")
		return
	}

	// Store metadata (API key + region)
	meta := map[string]string{}
	if req.APIKey != "" {
		meta["api_key"] = req.APIKey
	}
	if req.Region != "" {
		if req.Region != "global" && req.Region != "cn" {
			respondError(w, http.StatusBadRequest, "invalid region: must be 'global' or 'cn'")
			return
		}
		meta["region"] = req.Region
	}
	if len(meta) > 0 {
		metaJSON, encoded := h.encodeForStorage(w, meta)
		if !encoded {
			return
		}
		if err := h.store.UpdateProviderAccountMetadata(acc.ID, string(metaJSON)); err != nil {
			h.logger.Error("failed to update MiniMax account metadata", "error", err)
		}
	}

	// Hot-reload agents
	if h.minimaxAgentMgr != nil {
		h.minimaxAgentMgr.Reload()
	}
	h.invalidateMenubarSnapshot()

	respondJSON(w, http.StatusCreated, map[string]interface{}{
		"message": "account created",
		"id":      acc.ID,
		"name":    req.Name,
	})
}

func (h *Handler) minimaxAccountUpdate(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		respondError(w, http.StatusBadRequest, "valid account id is required")
		return
	}

	var req struct {
		Name    *string `json:"name"`
		APIKey  *string `json:"api_key"`
		Region  *string `json:"region"`
		Restore *bool   `json:"restore"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	acc, err := h.store.GetProviderAccountByID(id)
	if err != nil || acc == nil || acc.Provider != "minimax" {
		respondError(w, http.StatusNotFound, "account not found")
		return
	}

	// Restore a soft-deleted account
	if req.Restore != nil && *req.Restore {
		if err := h.store.UndeleteProviderAccountByID(id); err != nil {
			h.logger.Error("failed to restore MiniMax account", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to restore account")
			return
		}
	}

	// Update name
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		trimmedName := strings.TrimSpace(*req.Name)
		if !validProfileName.MatchString(trimmedName) {
			respondError(w, http.StatusBadRequest, "invalid account name")
			return
		}
		if err := h.store.RenameProviderAccount(id, trimmedName); err != nil {
			h.logger.Error("failed to rename MiniMax account", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to rename account")
			return
		}
	}

	// Update metadata (merge with existing)
	if req.APIKey != nil || req.Region != nil {
		existing := map[string]string{}
		if acc.Metadata != "" {
			json.Unmarshal([]byte(acc.Metadata), &existing)
		}
		if req.APIKey != nil && *req.APIKey != "" {
			existing["api_key"] = *req.APIKey
		}
		if req.Region != nil {
			if *req.Region != "" && *req.Region != "global" && *req.Region != "cn" {
				respondError(w, http.StatusBadRequest, "invalid region: must be 'global' or 'cn'")
				return
			}
			existing["region"] = *req.Region
		}
		metaJSON, encoded := h.encodeForStorage(w, existing)
		if !encoded {
			return
		}
		if err := h.store.UpdateProviderAccountMetadata(id, string(metaJSON)); err != nil {
			h.logger.Error("failed to update MiniMax account metadata", "error", err)
			respondError(w, http.StatusInternalServerError, "failed to update account")
			return
		}
	}

	if h.minimaxAgentMgr != nil {
		h.minimaxAgentMgr.Reload()
	}
	h.invalidateMenubarSnapshot()

	respondJSON(w, http.StatusOK, map[string]interface{}{"message": "account updated", "id": id})
}

func (h *Handler) minimaxAccountDelete(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		respondError(w, http.StatusBadRequest, "valid account id is required")
		return
	}
	if h.store == nil {
		respondError(w, http.StatusInternalServerError, "store not available")
		return
	}

	acc, err := h.store.GetProviderAccountByID(id)
	if err != nil || acc == nil || acc.Provider != "minimax" {
		respondError(w, http.StatusNotFound, "account not found")
		return
	}

	if err := h.store.MarkProviderAccountDeletedByID(id); err != nil {
		h.logger.Error("failed to delete MiniMax account", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to delete account")
		return
	}

	if h.minimaxAgentMgr != nil {
		h.minimaxAgentMgr.Reload()
	}
	h.invalidateMenubarSnapshot()

	respondJSON(w, http.StatusOK, map[string]interface{}{"message": "account deleted", "id": id})
}

// MiniMaxAccountsUsage returns current usage for all active MiniMax accounts.
func (h *Handler) MiniMaxAccountsUsage(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": []interface{}{}})
		return
	}
	accounts, err := h.store.QueryActiveProviderAccounts("minimax")
	if err != nil {
		h.logger.Error("failed to query MiniMax accounts", "error", err)
		respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": []interface{}{}})
		return
	}
	result := make([]map[string]interface{}, 0, len(accounts))
	for _, acc := range accounts {
		usage := h.buildMiniMaxCurrent(acc.ID)
		usage["accountId"] = acc.ID
		usage["accountName"] = acc.Name
		result = append(result, usage)
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": result})
}
