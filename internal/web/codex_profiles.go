package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

// DefaultCodexAccountID is the default account ID for single-account setups.
const DefaultCodexAccountID int64 = 1

// parseCodexAccountID extracts the account ID from query params, defaulting to 1.
func parseCodexAccountID(r *http.Request) int64 {
	accountStr := r.URL.Query().Get("account")
	if accountStr == "" {
		return DefaultCodexAccountID
	}
	accountID, err := strconv.ParseInt(accountStr, 10, 64)
	if err != nil || accountID <= 0 {
		return DefaultCodexAccountID
	}
	return accountID
}

// CodexProfile represents a saved Codex credential profile (mirrors agent.CodexProfile).
type CodexProfile struct {
	Name      string    `json:"name"`
	AccountID string    `json:"account_id"`
	UserID    string    `json:"user_id"`
	SavedAt   time.Time `json:"saved_at"`
	Tokens    struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		IDToken      string `json:"id_token"`
	} `json:"tokens"`
	APIKey string `json:"api_key,omitempty"`
}

type codexRefreshAuthCredentials struct {
	AccessToken  string
	RefreshToken string
	IDToken      string
	AccountID    string
	APIKey       string
}

// validProfileName checks if a profile name is valid (alphanumeric, hyphen, underscore).
var validProfileName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// codexProfilesDir returns the directory for storing Codex profiles.
func codexProfilesDir() string {
	// Docker: use /data
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return "/data/codex-profiles"
	}
	if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
		return "/data/codex-profiles"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".onwatch", "data", "codex-profiles")
}

// codexCompositeExternalID returns a composite external ID for deduplication.
func codexCompositeExternalID(accountID, userID string) string {
	if strings.TrimSpace(accountID) == "" {
		return ""
	}
	creds := &api.CodexCredentials{AccountID: accountID, UserID: userID}
	return creds.CompositeExternalID()
}

// codexCredUserID extracts the user ID from Codex credentials.
func codexCredUserID(creds *api.CodexCredentials) string {
	if creds == nil {
		return ""
	}
	if strings.TrimSpace(creds.UserID) != "" {
		return strings.TrimSpace(creds.UserID)
	}
	return api.ParseIDTokenUserID(creds.IDToken)
}

// codexRefreshUserID extracts the user ID from refresh credentials.
func codexRefreshUserID(creds *codexRefreshAuthCredentials) string {
	if creds == nil {
		return ""
	}
	return api.ParseIDTokenUserID(creds.IDToken)
}

// isDuplicateCodexProfile checks if a profile matches the given credentials.
func isDuplicateCodexProfile(profile CodexProfile, creds *api.CodexCredentials) bool {
	if strings.TrimSpace(profile.Name) == "" || creds == nil {
		return false
	}
	targetComposite := codexCompositeExternalID(creds.AccountID, codexCredUserID(creds))
	existingComposite := codexProfileCompositeExternalID(profile)
	if targetComposite != "" && existingComposite != "" {
		return existingComposite == targetComposite
	}
	existingUser := strings.TrimSpace(profile.UserID)
	if existingUser == "" {
		existingUser = api.ParseIDTokenUserID(profile.Tokens.IDToken)
	}
	newUser := codexCredUserID(creds)
	if existingUser == "" && newUser == "" {
		return false
	}
	if existingUser != "" && newUser != "" && existingUser == newUser {
		return true
	}
	return false
}

func codexProfileCompositeExternalID(profile CodexProfile) string {
	userID := strings.TrimSpace(profile.UserID)
	if userID == "" {
		userID = api.ParseIDTokenUserID(profile.Tokens.IDToken)
	}
	return codexCompositeExternalID(profile.AccountID, userID)
}

// listCodexProfiles returns all saved Codex profiles from disk.
func listCodexProfiles() ([]CodexProfile, error) {
	profilesDir := codexProfilesDir()
	if profilesDir == "" {
		return nil, fmt.Errorf("could not determine profiles directory")
	}
	entries, err := os.ReadDir(profilesDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read profiles directory: %w", err)
	}
	var profiles []CodexProfile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		profilePath := filepath.Join(profilesDir, entry.Name())
		profile, err := loadCodexProfile(profilePath)
		if err != nil {
			continue
		}
		profiles = append(profiles, *profile)
	}
	return profiles, nil
}

// loadCodexProfile loads a single Codex profile from disk.
func loadCodexProfile(path string) (*CodexProfile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var profile CodexProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return nil, err
	}
	if profile.Name == "" {
		base := filepath.Base(path)
		profile.Name = strings.TrimSuffix(base, ".json")
	}
	if strings.TrimSpace(profile.UserID) == "" {
		profile.UserID = api.ParseIDTokenUserID(profile.Tokens.IDToken)
	}
	return &profile, nil
}

// CodexProfiles handles profile management for Codex.
// GET /api/codex/profiles - list all profiles
// POST /api/codex/profiles - save current auth as a new profile (body: {name: "xxx"})
// DELETE /api/codex/profiles?name=xxx - delete a profile
// POST /api/codex/profiles/refresh?name=xxx - refresh a profile from current auth
func (h *Handler) CodexProfiles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.codexProfilesList(w, r)
	case http.MethodPost:
		// Check if this is a refresh request
		if r.URL.Query().Get("refresh") != "" {
			h.codexProfileRefresh(w, r)
		} else {
			h.codexProfileSave(w, r)
		}
	case http.MethodDelete:
		h.codexProfileDelete(w, r)
	default:
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// codexProfilesList returns all Codex profiles/accounts from the database.
func (h *Handler) codexProfilesList(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"profiles": []interface{}{}})
		return
	}

	accounts, err := h.store.QueryProviderAccounts("codex")
	if err != nil {
		h.logger.Error("failed to query Codex profiles", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query profiles")
		return
	}

	profiles := make([]map[string]interface{}, 0, len(accounts))
	for _, acc := range accounts {
		p := map[string]interface{}{
			"id":        acc.ID,
			"name":      acc.Name,
			"createdAt": acc.CreatedAt.Format(time.RFC3339),
		}
		if acc.DeletedAt != nil {
			p["deletedAt"] = acc.DeletedAt.Format(time.RFC3339)
		}
		profiles = append(profiles, p)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{"profiles": profiles})
}

// codexProfileSave saves the current Codex auth as a new profile.
func (h *Handler) codexProfileSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		respondError(w, http.StatusBadRequest, "profile name is required")
		return
	}
	if !validProfileName.MatchString(req.Name) {
		respondError(w, http.StatusBadRequest, "invalid profile name: use only letters, numbers, hyphens, and underscores")
		return
	}

	// Detect current Codex credentials
	creds := api.DetectCodexCredentials(h.logger)
	if creds == nil || (creds.AccessToken == "" && creds.APIKey == "") {
		respondError(w, http.StatusBadRequest, "no Codex credentials found. Run 'codex auth' first to authenticate")
		return
	}

	// Determine profiles directory
	profilesDir := codexProfilesDir()
	if profilesDir == "" {
		respondError(w, http.StatusInternalServerError, "could not determine profiles directory")
		return
	}
	if err := os.MkdirAll(profilesDir, 0o700); err != nil {
		respondError(w, http.StatusInternalServerError, "failed to create profiles directory")
		return
	}

	profilePath := filepath.Join(profilesDir, req.Name+".json")
	if _, err := os.Stat(profilePath); err == nil {
		respondError(w, http.StatusConflict, "profile already exists")
		return
	}

	// Check for duplicate accounts
	existingProfiles, err := listCodexProfiles()
	if err != nil {
		h.logger.Warn("failed to list existing profiles for duplicate check", "error", err)
	}
	for _, p := range existingProfiles {
		if isDuplicateCodexProfile(p, creds) {
			respondError(w, http.StatusConflict, "account "+creds.AccountID+" is already saved as profile "+p.Name)
			return
		}
	}

	profile := CodexProfile{
		Name:      req.Name,
		AccountID: creds.AccountID,
		UserID:    codexCredUserID(creds),
		SavedAt:   time.Now().UTC(),
		APIKey:    creds.APIKey,
	}
	profile.Tokens.AccessToken = creds.AccessToken
	profile.Tokens.RefreshToken = creds.RefreshToken
	profile.Tokens.IDToken = creds.IDToken

	data, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to marshal profile")
		return
	}
	if err := os.WriteFile(profilePath, data, 0o600); err != nil {
		respondError(w, http.StatusInternalServerError, "failed to write profile")
		return
	}

	// Ensure profile is active in the database
	if h.store != nil {
		externalID := codexCompositeExternalID(profile.AccountID, profile.UserID)
		if externalID == "" {
			externalID = profile.AccountID
		}
		h.store.GetOrCreateProviderAccountByExternalID("codex", req.Name, externalID)
		h.invalidateMenubarSnapshot()
	}

	respondJSON(w, http.StatusCreated, map[string]interface{}{
		"message":   "profile saved",
		"name":      req.Name,
		"accountID": creds.AccountID,
	})
}

// codexProfileDelete deletes a Codex profile.
func (h *Handler) codexProfileDelete(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		respondError(w, http.StatusBadRequest, "profile name is required")
		return
	}
	if !validProfileName.MatchString(name) {
		respondError(w, http.StatusBadRequest, "invalid profile name")
		return
	}

	profilesDir := codexProfilesDir()
	if profilesDir == "" {
		respondError(w, http.StatusInternalServerError, "could not determine profiles directory")
		return
	}

	profilePath := filepath.Join(profilesDir, name+".json")
	if _, err := os.Stat(profilePath); os.IsNotExist(err) {
		respondError(w, http.StatusNotFound, "profile not found")
		return
	}

	if err := os.Remove(profilePath); err != nil {
		respondError(w, http.StatusInternalServerError, "failed to delete profile")
		return
	}

	// Mark profile as deleted in database
	if h.store != nil {
		h.store.MarkProviderAccountDeleted("codex", name)
		h.invalidateMenubarSnapshot()
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "profile deleted",
		"name":    name,
	})
}

// codexProfileRefresh refreshes a profile with current Codex auth.
func (h *Handler) codexProfileRefresh(w http.ResponseWriter, r *http.Request) {
	// JS sends ?refresh=profileName, fall back to ?name= for direct API callers
	name := r.URL.Query().Get("refresh")
	if name == "" {
		name = r.URL.Query().Get("name")
	}
	if name == "" {
		respondError(w, http.StatusBadRequest, "profile name is required")
		return
	}
	if !validProfileName.MatchString(name) {
		respondError(w, http.StatusBadRequest, "invalid profile name")
		return
	}

	profilesDir := codexProfilesDir()
	if profilesDir == "" {
		respondError(w, http.StatusInternalServerError, "could not determine profiles directory")
		return
	}

	profilePath := filepath.Join(profilesDir, name+".json")
	if _, err := os.Stat(profilePath); os.IsNotExist(err) {
		respondError(w, http.StatusNotFound, "profile not found")
		return
	}

	// Load current auth from Codex auth.json or opencode-codex auth.json.
	// DetectCodexCredentials unifies both shapes (Codex wins when both exist).
	detected := api.DetectCodexCredentials(h.logger)
	if detected == nil || strings.TrimSpace(detected.AccessToken) == "" {
		respondError(w, http.StatusBadRequest, "cannot read auth: run 'codex auth' or 'opencode auth login' first")
		return
	}

	creds := &codexRefreshAuthCredentials{
		AccessToken:  strings.TrimSpace(detected.AccessToken),
		RefreshToken: strings.TrimSpace(detected.RefreshToken),
		IDToken:      strings.TrimSpace(detected.IDToken),
		AccountID:    strings.TrimSpace(detected.AccountID),
		APIKey:       strings.TrimSpace(detected.APIKey),
	}

	// Load existing profile
	existing, err := loadCodexProfile(profilePath)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "cannot read profile")
		return
	}

	// Check account override if account IDs differ
	if existing.AccountID != "" && creds.AccountID != "" && existing.AccountID != creds.AccountID {
		respondError(w, http.StatusConflict, "current auth is for account "+creds.AccountID+" but profile is linked to "+existing.AccountID+". Delete and re-save to change accounts.")
		return
	}

	// Update profile
	profile := *existing
	profile.AccountID = creds.AccountID
	profile.UserID = codexRefreshUserID(creds)
	profile.SavedAt = time.Now().UTC()
	profile.Tokens.AccessToken = creds.AccessToken
	profile.Tokens.RefreshToken = creds.RefreshToken
	profile.Tokens.IDToken = creds.IDToken
	if creds.APIKey != "" {
		profile.APIKey = creds.APIKey
	}

	data, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to marshal profile")
		return
	}
	if err := os.WriteFile(profilePath, data, 0o600); err != nil {
		respondError(w, http.StatusInternalServerError, "failed to write profile")
		return
	}

	// Ensure the profile is active in the database (undelete if previously deleted)
	if h.store != nil {
		externalID := codexCompositeExternalID(profile.AccountID, profile.UserID)
		if externalID == "" {
			externalID = profile.AccountID
		}
		h.store.GetOrCreateProviderAccountByExternalID("codex", name, externalID)
		h.invalidateMenubarSnapshot()
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"message":   "profile refreshed",
		"name":      name,
		"accountID": creds.AccountID,
	})
}
