package web

import (
	"net/http"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func (h *Handler) codexUsageAccounts() []map[string]interface{} {
	usages, _ := h.codexUsageAccountsOK()
	accounts := make([]map[string]interface{}, 0, len(usages))
	for _, usage := range usages {
		accounts = append(accounts, usage.Usage)
	}
	return accounts
}

// codexUsageAccountsOK is codexUsageAccounts with an explicit enumeration
// outcome and the read outcome of each account's builder. enumerated is false
// only when the account list itself could not be read; callers that cache
// per-account data must then keep their known accounts and prune nothing.
func (h *Handler) codexUsageAccountsOK() (accounts []menubarAccountUsage, enumerated bool) {
	if h.store == nil {
		return nil, true
	}

	// Only return active (non-deleted) accounts for dashboard rendering
	rows, err := h.store.QueryActiveProviderAccounts("codex")
	if err != nil {
		h.logger.Error("failed to query Codex accounts", "error", err)
		return nil, false
	}
	if len(rows) == 0 {
		rows = []store.ProviderAccount{
			{ID: DefaultCodexAccountID, Name: "default"},
		}
	}

	accounts = make([]menubarAccountUsage, 0, len(rows))
	for _, acc := range rows {
		usage, readOK, hasData := h.buildCodexCurrentOK(acc.ID)
		usage["accountId"] = acc.ID
		usage["accountName"] = acc.Name
		usage["id"] = acc.ID
		usage["name"] = acc.Name
		accounts = append(accounts, menubarAccountUsage{Usage: usage, ReadOK: readOK, HasData: hasData})
	}
	return accounts, true
}

func codexUsageAccountID(usage map[string]interface{}) int64 {
	if usage == nil {
		return DefaultCodexAccountID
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
	return DefaultCodexAccountID
}

func codexUsageAccountName(usage map[string]interface{}) string {
	if usage == nil {
		return ""
	}
	name, _ := usage["accountName"].(string)
	return name
}

func codexIsFreePlan(planType string) bool {
	return strings.EqualFold(strings.TrimSpace(planType), "free")
}

func codexNormalizedQuotaName(planType, quotaName string) string {
	if codexIsFreePlan(planType) && quotaName == "five_hour" {
		return "seven_day"
	}
	return quotaName
}

func codexNormalizeQuotasForPlan(planType string, quotas []api.CodexQuota) []api.CodexQuota {
	if len(quotas) == 0 {
		return quotas
	}
	out := make([]api.CodexQuota, 0, len(quotas))
	indexByName := make(map[string]int, len(quotas))
	for _, q := range quotas {
		normalized := q
		normalized.Name = codexNormalizedQuotaName(planType, q.Name)
		if idx, exists := indexByName[normalized.Name]; exists {
			// Keep the stronger sample if a legacy + normalized key collide.
			if normalized.Utilization >= out[idx].Utilization {
				out[idx] = normalized
			}
			continue
		}
		indexByName[normalized.Name] = len(out)
		out = append(out, normalized)
	}
	return out
}

// CodexUsage returns Codex usage for a single account by default, or all accounts with ?all=true.
func (h *Handler) CodexUsage(w http.ResponseWriter, r *http.Request) {
	all := strings.EqualFold(r.URL.Query().Get("all"), "true")
	if all {
		respondJSON(w, http.StatusOK, map[string]interface{}{
			"accounts": h.codexUsageAccounts(),
		})
		return
	}

	accountID := parseCodexAccountID(r)
	response := h.buildCodexCurrent(accountID)
	response["accountId"] = accountID
	respondJSON(w, http.StatusOK, response)
}

// CodexAccountsUsage returns Codex usage across all configured accounts.
func (h *Handler) CodexAccountsUsage(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"accounts": h.codexUsageAccounts(),
	})
}
