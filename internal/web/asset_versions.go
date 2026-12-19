package web

import (
	"crypto/sha256"
	"fmt"
	"html/template"
)

// staticAssetVersions fingerprints the stylesheet and scripts the layout
// loads. Static files are served with immutable caching, so a ?v= that only
// carried the release version left a browser on the old stylesheet after a
// local rebuild of the same version.
var staticAssetVersions = func() map[string]string {
	versions := map[string]string{}
	for _, name := range []string{"style.css", "app.js", "theme-init.js", "agent-readings.js", "v1.js", "appearance.js", "i18n.js", "handoff.css", "handoff.js", "workspace.css", "workspace.js", "portraits.js", "model-handoff.js", "relay142.js", "relay142-plans.js", "claude-manual.js", "claude-manual.css", "emimap-link.js", "emimap-link.css", "pet-studio.js", "pet-actors.css", "pet-personalities.js", "pet-actor-state.js", "pet-context.js", "pet-motion.js", "pet-actors.js", "wallet-settings.js", "away-indicator.js"} {
		data, err := staticFS.ReadFile("static/" + name)
		if err != nil {
			panic(err)
		}
		versions[name] = fmt.Sprintf("%x", sha256.Sum256(data))[:16]
	}
	return versions
}()

var assetTemplateFuncs = template.FuncMap{
	"uiText":                  uiText,
	"claudeManualRiskVersion": func() string { return claudeManualRiskVersion },
	"assetVersion": func(name string) string {
		if v, ok := staticAssetVersions[name]; ok {
			return v
		}
		panic("assetVersion: unknown asset " + name)
	},
}
