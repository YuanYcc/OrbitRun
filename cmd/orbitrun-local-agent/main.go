// SPDX-License-Identifier: AGPL-3.0-only
// Lightweight executable for the same guarded product entry point.
package main

import (
	"context"
	"fmt"
	"github.com/onllm-dev/onwatch/v2/internal/localcodinglab"
	"os"
	"os/signal"
)

func main() {
	ctx, end := signal.NotifyContext(context.Background(), os.Interrupt)
	defer end()
	if e := localcodinglab.CLI(ctx, os.Args[1:], os.Stdout); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
