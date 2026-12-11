// SPDX-License-Identifier: AGPL-3.0-only
package personalai

import (
	"context"
	"slices"
)

// Advice is a read-only view of one already eligible step. Indices are
// transient aliases, not IDs an external model can use to address a draft.
type Advice struct {
	Role   string
	Drafts []string
	Order  []int
}

// Advise rechecks the reviewed plan against current local evidence. A proposed
// ordering is accepted only as a full permutation of eligible options. It
// never changes the plan, its recommendation, queue, authorizations or costs.
func (s *Store) Advise(ctx context.Context, id string, rev int, digest, step string, order []int) (Advice, error) {
	if !keyRE.MatchString(step) {
		return Advice{}, ErrInput
	}
	v, err := s.load(ctx, id)
	if err != nil {
		return Advice{}, err
	}
	if v.Adopted || v.Revision != rev {
		return Advice{}, ErrState
	}
	if !digestRE.MatchString(digest) || digest != v.Fingerprint {
		return Advice{}, ErrReview
	}
	fresh, err := s.build(ctx, v.Blueprint, v.Policy)
	if err != nil {
		return Advice{}, err
	}
	if fingerprint(v.ID, rev, v.Blueprint, v.Policy, fresh) != digest {
		return Advice{}, ErrState
	}
	for _, d := range fresh.Steps {
		if d.ID != step {
			continue
		}
		if d.Selected == "" || len(d.Reasons) != 0 {
			return Advice{}, ErrBlocked
		}
		out := Advice{Role: d.Role}
		for _, o := range d.Options {
			if len(o.Reasons) == 0 && o.QuoteMicros != nil && *o.QuoteMicros == 0 {
				out.Drafts = append(out.Drafts, o.ID)
			}
		}
		if len(out.Drafts) < 2 {
			return Advice{}, ErrBlocked
		}
		if order != nil {
			if len(order) != len(out.Drafts) {
				return Advice{}, ErrInput
			}
			seen := [MaxChoices]bool{}
			for _, n := range order {
				if n < 1 || n > len(out.Drafts) || seen[n-1] {
					return Advice{}, ErrInput
				}
				seen[n-1] = true
			}
			out.Order = slices.Clone(order)
		}
		return out, nil
	}
	return Advice{}, ErrInput
}
