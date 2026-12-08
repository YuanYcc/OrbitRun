# Licensing

OrbitRun is a combined work.

GPL-3.0 section 13 allows a GPL-3.0 program to be combined with AGPL-3.0 code. The GPL continues to apply to the upstream onWatch portions. AGPL-3.0 section 13, the network-use source requirement, applies to the combination.

What that means here:

- `LICENSE` is the GNU Affero General Public License v3, verbatim. It covers OrbitRun's new code and is the license of the combined distribution.
- `LICENSE-GPL-3.0` is the upstream GNU General Public License v3, verbatim. It is not replaced and not edited.
- Upstream copyright notices in source files are left in place.
- New OrbitRun files carry `SPDX-License-Identifier: AGPL-3.0-only`.
- This project does not relicense upstream copyright to AGPL-only. That would need every upstream copyright holder.

There is no separate legal obstacle to this split. The obstacle would be claiming that unchanged onWatch files are no longer GPL-3.0. This repository does not do that.
