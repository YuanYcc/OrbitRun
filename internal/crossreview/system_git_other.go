//go:build !linux

// SPDX-License-Identifier: AGPL-3.0-only
//
package crossreview

// A non-Linux host must separately bind a trusted reader for local previews.
func SystemPacketGit() string { return "" }
