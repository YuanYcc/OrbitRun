package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/web"
)

// defaultAdminPass mirrors config.DefaultAdminPass for the helpers below.
const defaultAdminPass = config.DefaultAdminPass

// passSource says where the effective dashboard password came from.
type passSource int

const (
	// passFromDB: the stored password wins (it was set from the dashboard, or
	// the .env value is the default too).
	passFromDB passSource = iota
	// passFromEnvInitial: nothing stored yet - first start, store .env value.
	passFromEnvInitial
	// passFromEnvReplacesDefault: the stored password is still the default
	// and .env carries a real one - adopt it instead of locking the user out.
	passFromEnvReplacesDefault
)

// resolveAdminPassHash picks the effective password hash. dbHash is the hash
// stored in the database ("" when none), envPass the ONWATCH_ADMIN_PASS value.
func resolveAdminPassHash(dbHash, envPass string) (string, passSource) {
	if dbHash == "" {
		return sha256hex(envPass), passFromEnvInitial
	}
	if dbHash == sha256hex(defaultAdminPass) && envPass != defaultAdminPass {
		return sha256hex(envPass), passFromEnvReplacesDefault
	}
	return dbHash, passFromDB
}

// dashboardExposedToNetwork reports whether the bind address accepts
// connections from other machines.
func dashboardExposedToNetwork(host string) bool {
	switch strings.Trim(host, "[]") {
	case "127.0.0.1", "localhost", "::1":
		return false
	}
	return true
}

// loginHint is printed by the foreground parent on the very first start so a
// new user knows how to get into the dashboard. Once a database exists the
// password may have been changed, so nothing is printed.
func loginHint(defaultPass, dbExists bool, user string) string {
	if !defaultPass || dbExists {
		return ""
	}
	return fmt.Sprintf("Login: %s / %s (default - change it in Settings > Security or set ONWATCH_ADMIN_PASS in .env)", user, defaultAdminPass)
}

// startupNotices are the console lines the foreground parent prints after a
// successful start. The login hint is first-start only; the network exposure
// warning does not depend on the password or on an existing database, since
// neither makes an all-interfaces bind any less exposed. The daemon child
// logs the same exposure warning.
func startupNotices(defaultPass, dbExists bool, user, host string) []string {
	var lines []string
	if hint := loginHint(defaultPass, dbExists, user); hint != "" {
		lines = append(lines, hint)
	}
	if warn := networkHint(host); warn != "" {
		lines = append(lines, warn)
	}
	return lines
}

// networkHint warns that the dashboard accepts connections from other
// machines. Empty when the bind address is loopback.
func networkHint(host string) string {
	if !dashboardExposedToNetwork(host) {
		return ""
	}
	bind := host
	if bind == "" {
		bind = "0.0.0.0"
	}
	return "Dashboard is reachable from your network (bind address " + bind + ") - set ONWATCH_HOST=127.0.0.1 to keep it local"
}

// sha256hex returns the SHA-256 hex hash of a string.
func sha256hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", h)
}

// deriveEncryptionKey derives the runtime encryption key for sensitive settings.
// It must stay aligned with the web layer, which encrypts SMTP passwords using
// HKDF with the stored encryption salt when available.
func deriveEncryptionKey(passwordHash string) string {
	return web.DeriveEncryptionKey(passwordHash, nil)
}

// deriveLegacyEncryptionKey returns the pre-salt legacy key derivation used by
// older releases, for migration of previously encrypted SMTP passwords.
func deriveLegacyEncryptionKey(passwordHash string) string {
	if len(passwordHash) == 64 {
		return passwordHash
	}
	h := sha256.Sum256([]byte(passwordHash))
	return fmt.Sprintf("%x", h)
}

// initEncryptionSalt loads or generates the encryption salt for HKDF key derivation.
// If no salt exists in the database, a new one is generated and stored.
func initEncryptionSalt(db *store.Store, logger *slog.Logger) error {
	// Try to load existing salt
	saltHex, err := db.GetSetting("encryption_salt")
	if err == nil && saltHex != "" {
		// Decode and use existing salt
		salt, err := hex.DecodeString(saltHex)
		if err == nil && len(salt) == 16 {
			web.SetEncryptionSalt(salt)
			logger.Debug("Loaded encryption salt from database")
			return nil
		}
	}

	// Generate new salt
	salt, err := web.GenerateEncryptionSalt()
	if err != nil {
		return fmt.Errorf("failed to generate encryption salt: %w", err)
	}

	// Store salt in database
	if err := db.SetSetting("encryption_salt", hex.EncodeToString(salt)); err != nil {
		return fmt.Errorf("failed to store encryption salt: %w", err)
	}

	web.SetEncryptionSalt(salt)
	logger.Info("Generated and stored new encryption salt")
	return nil
}

func configureDashboardAuth(cfg *config.Config, db *store.Store, logger *slog.Logger) error {
	// Initialize or load encryption salt for HKDF key derivation
	if err := initEncryptionSalt(db, logger); err != nil {
		logger.Warn("Failed to initialize encryption salt", "error", err)
	}

	// Password precedence: a password set from the dashboard (stored in the
	// DB) wins over .env. While the stored one is still the default, a real
	// ONWATCH_ADMIN_PASS replaces it so nobody is locked out (issue #117).
	if desktopRun != nil {
		var err error
		cfg.AdminPassHash, err = web.HashPassword(cfg.AdminPass)
		if err != nil {
			return fmt.Errorf("create desktop sign-in: %w", err)
		}
	} else {
		dbHash, hashErr := db.GetUser(cfg.AdminUser)
		if hashErr != nil {
			logger.Warn("Failed to read stored dashboard user", "error", hashErr)
			dbHash = ""
		}
		hash, src := resolveAdminPassHash(dbHash, cfg.AdminPass)
		cfg.AdminPassHash = hash
		switch src {
		case passFromDB:
			logger.Info("Using database-stored password for auth")
		case passFromEnvInitial:
			if storeErr := db.UpsertUser(cfg.AdminUser, cfg.AdminPassHash); storeErr != nil {
				logger.Warn("Failed to store initial password hash", "error", storeErr)
				break
			}
			logger.Info("Stored initial password hash in database")
		case passFromEnvReplacesDefault:
			if storeErr := db.UpsertUser(cfg.AdminUser, cfg.AdminPassHash); storeErr != nil {
				logger.Warn("Failed to store password hash from ONWATCH_ADMIN_PASS", "error", storeErr)
				break
			}
			logger.Info("Replaced default dashboard password with ONWATCH_ADMIN_PASS")
		}
	}
	if cfg.AdminPassHash == sha256hex(defaultAdminPass) {
		logger.Warn("USING DEFAULT PASSWORD - dashboard login is " + cfg.AdminUser + " / " + defaultAdminPass +
			" - set ONWATCH_ADMIN_PASS in .env or change it in Settings > Security")
	}
	// Independent of the password: a real password does not make an
	// all-interfaces bind any less exposed.
	if hint := networkHint(cfg.Host); hint != "" {
		logger.Warn(hint)
	}
	return nil
}
