# Codex CLI in the Agent monitor

The Codex card reports three separate observations:

* **CLI detected/not found**: local filesystem/installation metadata for the command. This does not execute the program, verify its publisher or test that its dependencies work.
* **Account not verified**: an executable, authentication file, or old quota sample does not verify a current sign-in. Discovery never reads a token and does not switch the app out of its active profile.
* **Quota**: only actual stored provider samples can supply numbers. With an empty trial profile, a detected CLI with no quota sample is expected.

Windows checks the current PATH, per-user and machine App Paths registrations for codex.exe and registered PATH entries (including changes after Explorer started). It also checks the official standalone installer's CODEX_INSTALL_DIR and default bin under Local App Data, npm global prefix / roaming npm directory, WinGet links, and the user .local/bin directory. Known Folders follow redirection even when the preview runs with an isolated profile. Only exact command names are probed, on local fixed/removable/RAM drives. Electron GUI bundles, relative paths, remote drive roots, and registered targets that do not exist are not installation evidence. Absolute paths are not returned by the API.

An unregistered portable copy outside these directories, a shell-only alias, and a CLI installed only inside WSL are not discoverable by this Windows check. No full-drive scan, install, shell launch or quota request is performed by discovery. macOS/Linux use the executable on PATH. This change is specific to Codex; other Agent cards keep their previous evidence rules.

[Official standalone installer](https://releases.openai.com/codex/install.ps1) · [Codex CLI source and npm installation](https://github.com/openai/codex)
