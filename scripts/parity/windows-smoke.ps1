# SPDX-License-Identifier: AGPL-3.0-only
# Run from the repository root with PowerShell 7+, native Go and Git for Windows.
# This verifies a headless Windows run. It does not install the app or touch live Agents.
[CmdletBinding()]
param(
    [Parameter()][string] $BuildOutputDirectory,
    [Parameter()][switch] $KeepScratch
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
if (-not $IsWindows) { throw 'Use native Windows (not Linux with GOOS=windows).' }
if (-not (Test-Path -LiteralPath './go.mod' -PathType Leaf)) { throw 'Run from the OrbitRun repository root.' }
$goPath = (Get-Command go -CommandType Application).Source | Select-Object -First 1
$gitPath = (Get-Command git -CommandType Application).Source | Select-Object -First 1

function Run-Native([string] $Program, [string[]] $Arguments) {
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "${Program} exited with code $LASTEXITCODE" }
}
function Select-LoopbackPort {
    $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, 0)
    try { $listener.Start(); return ([System.Net.IPEndPoint] $listener.LocalEndpoint).Port }
    finally { $listener.Stop() }
}

$scratch = Join-Path ([System.IO.Path]::GetTempPath()) ('orbitrun-win-' + [guid]::NewGuid().ToString('N'))
$prevCgo = $env:CGO_ENABLED
$proc = $null
$outRead = $null
$errRead = $null

try {
    $null = New-Item -ItemType Directory -Path $scratch
    $env:CGO_ENABLED = '0'
    $target = (Run-Native $goPath @('env','GOOS','GOARCH')) -join '/'
    if ($target -notin @('windows/amd64','windows/arm64')) { throw "Unexpected Go build target: $target" }
    $cli = Join-Path $scratch 'orbitrun-cli.exe'
    $tray = Join-Path $scratch 'orbitrun.exe'
    Run-Native $goPath @('build','-trimpath','-o',$cli,'./cmd/onwatch')
    Run-Native $goPath @('build','-trimpath','-tags','menubar','-o',$tray,'./cmd/onwatch')
    $meta = (Run-Native $goPath @('version','-m',$tray)) -join "`n"
    if ($meta -notmatch 'GOOS=windows' -or $meta -notmatch 'tags=menubar') { throw 'Unexpected tray build metadata.' }
    Run-Native $goPath @('test','./internal/vault','-run','^TestDPAPIRoundTrip$','-count=1','-v')
    Run-Native $cli @('--version')
    Run-Native $tray @('menubar','--help')

    $fixture = Join-Path $scratch 'fixture.md'
    $pkg = Join-Path $scratch 'handoff'
    $repo = Join-Path $scratch 'repo'
    Set-Content -LiteralPath $fixture -Encoding utf8NoBOM -Value 'Windows handoff fixture'
    Run-Native $cli @('handoff','export','--task=Windows smoke handoff','--file',$fixture,'--out',$pkg)
    Run-Native $cli @('handoff','verify','--in',$pkg)
    $brief = (Run-Native $cli @('handoff','brief','--in',$pkg,'--to','codex')) -join "`n"
    if ($brief -notmatch 'Windows smoke handoff' -or $brief -notmatch '1 checked local attachment' -or $brief -match 'fixture\.md') { throw 'Unexpected handoff brief.' }
    $null = New-Item -ItemType Directory -Path $repo
    Run-Native $gitPath @('-C',$repo,'init','-q')
    Run-Native $gitPath @('-C',$repo,'-c','user.email=orbitrun-smoke@example.invalid','-c','user.name=OrbitRun Smoke','-c','commit.gpgsign=false','-c','core.hooksPath=NUL','commit','--allow-empty','-qm','Windows smoke fixture')
    $import = (Run-Native $cli @('handoff','import','--in',$pkg,'--repo',$repo)) -join "`n"
    if ($import -notmatch 'copied: 1' -or $import -notmatch 'conflicts: 0') { throw 'Expected exactly one imported attachment and no conflicts.' }
    $checkpoint = @(Get-ChildItem -LiteralPath (Join-Path $repo '.soundingline/worktrees') -Filter '.soundingline-checkpoint.json' -Force -Recurse)
    if ($checkpoint.Count -ne 1) { throw 'Expected one handoff checkpoint.' }
    $imported = Join-Path $checkpoint[0].Directory.FullName 'context/fixture.md'
    if ((Get-FileHash -LiteralPath $imported).Hash -ne (Get-FileHash -LiteralPath $fixture).Hash) { throw 'Imported handoff bytes differ.' }

    $profileDir = Join-Path $scratch 'profile'
    $local = Join-Path $profileDir 'AppData/Local'
    $roaming = Join-Path $profileDir 'AppData/Roaming'
    $temp = Join-Path $scratch 'process-temp'
    foreach ($path in @($local, $roaming, $temp)) { $null = New-Item -ItemType Directory -Path $path -Force }
    $port = Select-LoopbackPort
    $adminPass = [guid]::NewGuid().ToString('N')
    $uri = "http://127.0.0.1:$port"
    $start = [System.Diagnostics.ProcessStartInfo]::new()
    $start.FileName = $cli # Stub tray backend, so smoke test does not need a logged-in desktop.
    $start.WorkingDirectory = $scratch
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $start.Environment.Clear()
    foreach ($name in @('SystemRoot','windir','ComSpec','SystemDrive','OS','PATHEXT','ProgramData','ProgramFiles','ProgramFiles(x86)','CommonProgramFiles')) {
        $value = [Environment]::GetEnvironmentVariable($name)
        if ($null -ne $value) { $start.Environment[$name] = $value }
    }
    $start.Environment['PATH'] = Join-Path $env:SystemRoot 'System32'
    $start.Environment['HOME'] = $profileDir
    $start.Environment['USERPROFILE'] = $profileDir
    $start.Environment['LOCALAPPDATA'] = $local
    $start.Environment['APPDATA'] = $roaming
    $start.Environment['TEMP'] = $temp
    $start.Environment['TMP'] = $temp
    $start.Environment['ONWATCH_HOST'] = '127.0.0.1'
    $start.Environment['ONWATCH_AUTH_MODE'] = 'local'
    $start.Environment['ONWATCH_ADMIN_USER'] = 'smoke'
    $start.Environment['ONWATCH_ADMIN_PASS'] = $adminPass
    $start.Environment['HTTP_PROXY'] = 'http://127.0.0.1:1'
    $start.Environment['HTTPS_PROXY'] = 'http://127.0.0.1:1'
    $start.Environment['NO_PROXY'] = '127.0.0.1,localhost'
    foreach ($arg in @('--test','--debugstdout',"--port=$port","--db=$(Join-Path $scratch 'smoke.db')")) { $start.ArgumentList.Add($arg) }
    $proc = [System.Diagnostics.Process]::Start($start)
    $outRead = $proc.StandardOutput.ReadToEndAsync()
    $errRead = $proc.StandardError.ReadToEndAsync()

    $ready = $false
    for ($i = 0; $i -lt 45 -and -not $proc.HasExited; $i++) {
        try {
            $health = Invoke-RestMethod -Uri "$uri/api/v1/health" -NoProxy -TimeoutSec 2
            if ($health.ok -eq $true -and $health.service -eq 'onwatch' -and -not $proc.HasExited) { $ready = $true; break }
        } catch { }
        Start-Sleep -Milliseconds 500
    }
    if (-not $ready) { throw 'Native Windows service did not reach health.' }
    $login = Invoke-WebRequest -Uri "$uri/login" -NoProxy -TimeoutSec 10 -SessionVariable dashSession
    if ($login.Content -notmatch 'name="username"') { throw 'Dashboard login form missing.' }
    $dash = Invoke-WebRequest -Uri "$uri/login" -Method Post -Body @{ username='smoke'; password=$adminPass } -WebSession $dashSession -NoProxy -TimeoutSec 10
    foreach ($section in @('id="agent-monitor"','id="handoff-workbench"')) {
        if (-not $dash.Content.Contains($section)) { throw "Authenticated dashboard is missing $section" }
    }
    $agentResult = Invoke-RestMethod -Uri "$uri/api/v1/agents" -WebSession $dashSession -NoProxy -TimeoutSec 10
    if (@($agentResult.agents).Count -lt 2) { throw 'Agent registry did not return the expected list.' }
    $status = @($agentResult.agents | ForEach-Object { $_.status })
    if ($status -contains 'live' -or $status -contains 'history') { throw 'Fresh Windows profile unexpectedly reported live or historical Agent samples.' }
    Write-Host 'PASS: native DPAPI round trip, default + tray builds, CLI handoff export/verify/brief/import, health, authenticated dashboard + Agent registry.'
    Write-Host 'NOT EXERCISED: interactive tray/WebView2, shell UI, install/autostart, or real Agent credentials/provider polling.'
    if ($BuildOutputDirectory) {
        $null = New-Item -ItemType Directory -Path $BuildOutputDirectory -Force
        Copy-Item -LiteralPath $cli, $tray -Destination $BuildOutputDirectory
    }
} finally {
    if ($null -ne $proc) {
        if (-not $proc.HasExited) { $proc.Kill($true) }
        $proc.WaitForExit()
        if ($KeepScratch) {
            if ($null -ne $outRead) { $outRead.GetAwaiter().GetResult() | Set-Content -LiteralPath (Join-Path $scratch 'process.stdout.log') -Encoding utf8NoBOM }
            if ($null -ne $errRead) { $errRead.GetAwaiter().GetResult() | Set-Content -LiteralPath (Join-Path $scratch 'process.stderr.log') -Encoding utf8NoBOM }
        }
        $proc.Dispose()
    }
    $env:CGO_ENABLED = $prevCgo
    if ($KeepScratch) { Write-Host "Synthetic smoke files retained at $scratch" }
    elseif (Test-Path -LiteralPath $scratch) { Remove-Item -LiteralPath $scratch -Recurse -Force }
}
