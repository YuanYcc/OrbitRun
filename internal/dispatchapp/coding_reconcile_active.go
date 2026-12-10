// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"context"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
)

// Either a direct turn/start ACK or a strictly matched readback may win this
// race. They may only bind ONE native identity to the already-fenced run.
// A delayed ACK for another turn, or a stale read after the terminal writer,
// cannot overwrite the row. No remote operation or state transition here.
func (s *Service) bindObservedCodingTurn(ctx context.Context, sc CodingScope, session, thread, turn, message string) error {
	if !nativeID(session) || !nativeID(thread) || !nativeID(turn) || message == "" {
		return dispatchflow.ErrUncertain
	}
	r, e := s.db.ExecContext(ctx, `UPDATE dispatch_coding_v1
 SET stage='tracking', turn=?, observed_ms=?
 WHERE task=? AND run=? AND scope=? AND session=? AND thread=? AND message=?
 AND fenced_ms IS NOT NULL AND terminal='' AND receipt='' AND terminal_source=''
 AND (stage='turn-requested' AND turn='' OR stage='tracking' AND turn=?)
 AND EXISTS(SELECT 1 FROM dispatchq_leases l WHERE l.task=dispatch_coding_v1.task AND l.run=dispatch_coding_v1.run)`,
		turn, time.Now().UnixMilli(), sc.Task, sc.Run, sc.Digest(), session, thread, message, turn)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil || n != 1 {
		return dispatchflow.ErrUncertain
	}
	return nil
}
