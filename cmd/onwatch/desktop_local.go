// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"path/filepath"

	"github.com/onllm-dev/onwatch/v2/internal/config"
)

type desktopInstance struct {
	listener               net.Listener
	root, ticket, password string
	stop                   chan struct{}
}

// Set before starting the backend; immutable until the process exits.
var desktopRun *desktopInstance

// The native app only opens this first-party download outside its local web view.
const desktopPetDownloadURL = "https://github.com/YuanYcc/OrbitRun/releases/download/pet-pack-v1.0.0/OrbitRun-Desktop-Pets-HD.zip"

func newDesktopInstance(root string) (*desktopInstance, error) {
	var secrets [64]byte
	if _, err := rand.Read(secrets[:]); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	return &desktopInstance{
		listener: ln, root: root, ticket: hex.EncodeToString(secrets[:32]),
		password: hex.EncodeToString(secrets[32:]), stop: make(chan struct{}),
	}, nil
}

func (d *desktopInstance) configure(c *config.Config) {
	c.Port = d.listener.Addr().(*net.TCPAddr).Port
	c.Host = "127.0.0.1"
	c.BasePath = ""
	c.DBPath = filepath.Join(d.root, "orbitrun.db")
	c.APIIntegrationsDir = filepath.Join(d.root, "api-integrations")
	c.AuthMode = config.AuthModeLocal
	c.AdminUser = "desktop"
	c.AdminPass = d.password
	c.MetricsToken = d.password // avoid exposing local metrics without authentication
	c.SecureCookies = false     // pre-bound loopback HTTP only
	c.DebugMode = true
	c.TestMode = true // no companion/service enrollment
}
