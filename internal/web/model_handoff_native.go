// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

//go:embed bridge/dsh_sdk.py
var dshSDKScript []byte

type nativeHandoffResult struct {
	Session string
	Text    string
}
type boundedHandoffOutput struct{ bytes.Buffer }

func (b *boundedHandoffOutput) Write(data []byte) (int, error) {
	if b.Buffer.Len()+len(data) > 512<<10 {
		return 0, errors.New("bridge output exceeded limit")
	}
	return b.Buffer.Write(data)
}
func handoffNative(ctx context.Context, model, content string) (nativeHandoffResult, error) {
	var result nativeHandoffResult
	if !slices.Contains(nativeHandoffModels(), model) || len(content) > 180<<10 {
		return result, errNative
	}
	bridge := os.Getenv("ORBITRUN_DSH_PYTHON")
	dir, err := os.MkdirTemp("", "orbitrun-bridge-")
	if err != nil {
		return result, errNative
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "dsh_sdk.py")
	if os.WriteFile(script, dshSDKScript, 0600) != nil {
		return result, errNative
	}
	// Operator explicitly provisions a trusted, isolated, no-tools DSH SDK bridge.
	// Do not use a shell, pass credentials in argv, or let browser choose executable paths.
	command := exec.CommandContext(ctx, bridge, "-I", script)
	command.WaitDelay = 2 * time.Second
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "DSH_HOME=" + os.Getenv("ORBITRUN_DSH_SDK_HOME")}
	for _, k := range []string{"HOME", "USERPROFILE", "SYSTEMROOT", "TEMP", "TMP", "LANG"} {
		if v, ok := os.LookupEnv(k); ok {
			command.Env = append(command.Env, k+"="+v)
		}
	}
	command.Env = append(command.Env, "DEEPSEEK_API_KEY="+os.Getenv("ORBITRUN_HANDOFF_DEEPSEEK_API_KEY"))
	body, _ := json.Marshal(map[string]string{"model": model, "context": content})
	command.Stdin = bytes.NewReader(body)
	var out boundedHandoffOutput
	command.Stdout = &out
	command.Stderr = io.Discard
	if command.Run() != nil || json.Unmarshal(out.Bytes(), &result) != nil || strings.TrimSpace(result.Session) == "" || strings.TrimSpace(result.Text) == "" {
		return nativeHandoffResult{}, errNative
	}
	return result, nil
}
