// SPDX-License-Identifier: AGPL-3.0-only
// Package dshbridge embeds the reviewable, optional DSH Web wallet integration.
// Merely retrieving these files neither activates the bridge nor requests account data.
package dshbridge

import "embed"

//go:embed README.md README.zh-CN.md MANAGED.md wallet-overlay.yml wallet.mjs
var Files embed.FS
