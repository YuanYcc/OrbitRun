"""Compatibility tombstone for the retired OrbitRun HTTP relay. SPDX-License-Identifier: AGPL-3.0-only"""

if __name__ == "__main__":
    raise SystemExit(
        "Legacy automatic HTTP handoff is retired. No event or token was read, "
        "and no request was sent. Use a reviewed manual handoff instead."
    )
