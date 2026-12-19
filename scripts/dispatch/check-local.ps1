# SPDX-License-Identifier: AGPL-3.0-only
# Discovery only. Does not invoke providers, read credentials, install or sign in.
$ErrorActionPreference = 'Stop'
"Windows: $([System.Environment]::OSVersion.VersionString)"
foreach ($name in @('codex','claude')) {
    $hit = Get-Command -Name $name -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($null -eq $hit) { "$name : MISSING"; continue }
    if ([System.IO.Path]::GetExtension($hit.Path) -ine '.exe') {
        "$name : wrapper detected, not an eligible pinned native executable; do not substitute a shell"
    } else { "$name : exe present; not proof of account, model, quota or billing" }
}
'No provider contacted. Production account/workspace binding and separate authorization remain required.'
