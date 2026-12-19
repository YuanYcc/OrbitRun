// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/quotapredict"
)

func runSoundingPredict(args []string, out io.Writer, now time.Time) error {
	path := flagValue(args, "--history")
	if path == "" {
		return errors.New("sounding predict: --history is required")
	}
	if raw := flagValue(args, "--as-of"); raw != "" {
		cutoff, err := time.Parse(time.RFC3339, raw)
		if err != nil || cutoff.After(now) {
			return errors.New("sounding predict: --as-of must be an RFC3339 time no later than now")
		}
		now = cutoff
	}
	const maxBytes = 1 << 20
	// Check before opening, so an ordinary FIFO or device cannot hang the CLI.
	pre, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !pre.Mode().IsRegular() || pre.Size() > maxBytes {
		return errors.New("sounding predict: history must be a regular file no larger than 1 MiB")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > maxBytes {
		return errors.New("sounding predict: history must be a regular file no larger than 1 MiB")
	}
	r := &io.LimitedReader{R: f, N: maxBytes + 1}
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	var s []quotapredict.Sample
	if err = d.Decode(&s); err != nil {
		return fmt.Errorf("sounding predict: history: %w", err)
	}
	if err = d.Decode(new(any)); err != io.EOF || r.N == 0 || s == nil {
		return errors.New("sounding predict: history must be one JSON array no larger than 1 MiB")
	}
	key := quotapredict.Key{
		Platform: flagValue(args, "--platform"), Account: flagValue(args, "--account"),
		Model: flagValue(args, "--model"), TaskType: flagValue(args, "--task-type"), Window: flagValue(args, "--window"),
	}
	p, err := quotapredict.Forecast(s, key, now)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(p)
}
