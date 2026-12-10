//go:build !linux

// SPDX-License-Identifier: AGPL-3.0-only
package localcodinglab

import "context"

func platformPlan() (Plan, error)                                 { return Plan{}, ErrHost }
func platformStatus(string) (Report, error)                       { return Report{}, ErrHost }
func platformRun(context.Context, string, string) (Report, error) { return Report{}, ErrHost }
