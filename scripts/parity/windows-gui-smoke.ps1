# SPDX-License-Identifier: AGPL-3.0-only
# For an explicitly approved Windows QA host, not an unattended install.
[CmdletBinding()]
param(
  [Parameter(Mandatory)][string]$Binary,
  [Parameter(Mandatory)][ValidatePattern('^[a-f0-9]{40}$')][string]$SourceSha
)
Set-StrictMode -Version Latest
$ErrorActionPreference='Stop'
function Blocked([string]$Reason) {
  Write-Output "GUI_BLOCKED host=windows-window reason=$Reason"
  exit 78
}
if (-not $IsWindows -or [Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64') {
  Blocked 'native_windows_x64_required'
}
$exe=(Resolve-Path -LiteralPath $Binary).Path
if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) { throw 'Expected a built GUI executable.' }
$goInfo = & go version -m $exe
if ($LASTEXITCODE -ne 0) { throw 'Unable to inspect exact build metadata.' }
foreach ($marker in @("vcs.revision=$SourceSha",'vcs.modified=false','GOOS=windows','GOARCH=amd64','CGO_ENABLED=0','-tags=orbitdesktop')) {
  if ($goInfo -cnotcontains "`tbuild`t$marker") { throw "GUI_FAIL exact build metadata mismatch: $marker" }
}
$read = [IO.BinaryReader]::new([IO.File]::OpenRead($exe))
try {
  if ($read.ReadUInt16() -ne 0x5a4d) { throw 'GUI_FAIL expected MZ signature' }
  $read.BaseStream.Position = 0x3c
  $pe = $read.ReadUInt32()
  if ($pe -gt ($read.BaseStream.Length - 96)) { throw 'GUI_FAIL invalid PE offset' }
  $read.BaseStream.Position = $pe
  if ($read.ReadUInt32() -ne 0x4550 -or $read.ReadUInt16() -ne 0x8664) { throw 'GUI_FAIL expected PE AMD64' }
  $read.BaseStream.Position = $pe + 24
  if ($read.ReadUInt16() -ne 0x20b) { throw 'GUI_FAIL expected PE32+' }
  $read.BaseStream.Position = $pe + 24 + 68
  if ($read.ReadUInt16() -ne 2) { throw 'GUI_FAIL expected Windows GUI subsystem' }
} finally { $read.Dispose() }
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
public static class OrbitRunWindowSmoke {
  private delegate bool Visit(IntPtr hwnd, IntPtr data);
  [StructLayout(LayoutKind.Sequential)]
  private struct Rect { public int Left, Top, Right, Bottom; }
  [DllImport("user32.dll")] private static extern IntPtr GetProcessWindowStation();
  [DllImport("user32.dll")] private static extern IntPtr GetThreadDesktop(uint tid);
  [DllImport("kernel32.dll")] private static extern uint GetCurrentThreadId();
  [DllImport("user32.dll")] private static extern IntPtr OpenInputDesktop(uint flags, bool inherit, uint access);
  [DllImport("user32.dll")] private static extern bool CloseDesktop(IntPtr h);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] private static extern bool GetUserObjectInformation(IntPtr h, int index, StringBuilder b, uint size, out uint needed);
  [DllImport("wtsapi32.dll", CharSet=CharSet.Unicode)] private static extern bool WTSQuerySessionInformation(IntPtr h, int session, int field, out IntPtr data, out int bytes);
  [DllImport("wtsapi32.dll")] private static extern void WTSFreeMemory(IntPtr data);
  [DllImport("user32.dll")] private static extern bool EnumWindows(Visit cb, IntPtr l);
  [DllImport("user32.dll")] private static extern bool EnumChildWindows(IntPtr h, Visit cb, IntPtr l);
  [DllImport("user32.dll")] private static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] private static extern bool IsIconic(IntPtr h);
  [DllImport("user32.dll")] private static extern bool GetWindowRect(IntPtr h, out Rect rect);
  [DllImport("user32.dll")] private static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] private static extern int GetClassName(IntPtr h, StringBuilder b, int count);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] private static extern int GetWindowText(IntPtr h, StringBuilder b, int count);
  private static string Name(IntPtr h) {
    var s = new StringBuilder(128);
    uint needed;
    return h != IntPtr.Zero && GetUserObjectInformation(h, 2, s, (uint)(s.Capacity*2), out needed) ? s.ToString() : "";
  }
  public static bool Interactive(int session) {
    if (session <= 0 || !String.Equals(Name(GetProcessWindowStation()),"WinSta0",StringComparison.OrdinalIgnoreCase)
       || !String.Equals(Name(GetThreadDesktop(GetCurrentThreadId())),"Default",StringComparison.OrdinalIgnoreCase)) return false;
    IntPtr data; int size;
    if (!WTSQuerySessionInformation(IntPtr.Zero,session,8,out data,out size)) return false;
    try { if (data == IntPtr.Zero || size < 4 || Marshal.ReadInt32(data) != 0) return false; }
    finally { if (data != IntPtr.Zero) WTSFreeMemory(data); }
    var input = OpenInputDesktop(0,false,1); // DESKTOP_READOBJECTS only.
    if (input == IntPtr.Zero) return false;
    try { return String.Equals(Name(input),"Default",StringComparison.OrdinalIgnoreCase); }
    finally { CloseDesktop(input); }
  }
  private static string Class(IntPtr h) {
    var s = new StringBuilder(160); GetClassName(h,s,s.Capacity); return s.ToString();
  }
  public static IntPtr WindowWithWebView(int appPid) {
    IntPtr found=IntPtr.Zero;
    EnumWindows((h,unused) => {
      uint pid; Rect rect; var title=new StringBuilder(160);
      GetWindowThreadProcessId(h,out pid);
      if (pid != (uint)appPid || !IsWindowVisible(h) || IsIconic(h) ||
          !GetWindowRect(h,out rect) || rect.Right-rect.Left<160 || rect.Bottom-rect.Top<120 ||
          !String.Equals(Class(h),"webview",StringComparison.OrdinalIgnoreCase)) return true;
      GetWindowText(h,title,title.Capacity);
      if (title.ToString()!="OrbitRun") return true;
      bool child=false;
      EnumChildWindows(h,(c,ignored)=>{
        var cls=Class(c);
        if (IsWindowVisible(c) && (cls.StartsWith("Chrome_WidgetWin_",StringComparison.Ordinal) ||
            cls=="Chrome_RenderWidgetHostHWND")) { child=true; return false; }
        return true;
      },IntPtr.Zero);
      if (child) { found=h; return false; }
      return true;
    },IntPtr.Zero);
    return found;
  }
}
'@
$session=[Diagnostics.Process]::GetCurrentProcess().SessionId
if (-not [OrbitRunWindowSmoke]::Interactive($session)) { Blocked 'no_active_interactive_desktop' }
$id='{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
$runtime = $null
foreach ($key in @("HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\$id","HKCU:\Software\Microsoft\EdgeUpdate\Clients\$id")) {
  $v=Get-ItemPropertyValue -LiteralPath $key -Name pv -ErrorAction SilentlyContinue
  $pv=[Version]'0.0.0.0'
  if ([Version]::TryParse($v,[ref]$pv) -and $pv -gt [Version]'0.0.0.0') { $runtime=$pv; break }
}
if ($null -eq $runtime) { Blocked 'official_evergreen_webview2_runtime_not_detected' }
$root=[IO.Directory]::CreateTempSubdirectory('orbitrun-gui-smoke-').FullName
$p=$null
try {
  foreach ($dir in @('Local','Roaming','Home','Work','Temp')) {
    [void][IO.Directory]::CreateDirectory((Join-Path $root $dir))
  }
  $si=[Diagnostics.ProcessStartInfo]::new()
  $si.FileName=$exe
  $si.WorkingDirectory=Join-Path $root 'Work'
  $si.UseShellExecute=$false
  $si.Environment.Clear()
  $si.Environment['SystemRoot']=$env:SystemRoot
  $si.Environment['WINDIR']=$env:SystemRoot
  $si.Environment['PATH']=Join-Path $env:SystemRoot 'System32'
  $si.Environment['LOCALAPPDATA']=Join-Path $root 'Local'
  $si.Environment['APPDATA']=Join-Path $root 'Roaming'
  $si.Environment['USERPROFILE']=Join-Path $root 'Home'
  $si.Environment['HOME']=Join-Path $root 'Home'
  $si.Environment['TEMP']=Join-Path $root 'Temp'
  $si.Environment['TMP']=Join-Path $root 'Temp'
  $si.Environment['CODEX_AUTO_START_5H']='false'
  $si.Environment['CODEX_AUTO_START_7D']='false'
  $si.Environment['ANTHROPIC_AUTO_START_5H']='false'
  $p=[Diagnostics.Process]::Start($si)
  $stable=0
  $last=[IntPtr]::Zero
  for ($i=0; $i -lt 48; $i++) {
    if ($p.HasExited) { throw "GUI_FAIL OrbitRun exited before a native window was observed ($($p.ExitCode))" }
    $win=[OrbitRunWindowSmoke]::WindowWithWebView($p.Id)
    if ($win -eq [IntPtr]::Zero) { $stable=0 } elseif ($win -eq $last) { $stable++ } else { $stable=1 }
    $last=$win
    if ($stable -ge 3) {
      Write-Output "GUI_WINDOW_OBSERVED host=windows-active-session source=$SourceSha native_stack=Win32+WebView2 runtime=$runtime pid=$($p.Id) hwnd=$win release_E=unassessed"
      return
    }
    Start-Sleep -Milliseconds 500
  }
  throw 'GUI_FAIL no stable app-owned OrbitRun/WebView2 window was observed'
} finally {
  if ($null -ne $p) {
    if (-not $p.HasExited) {
      [void]$p.CloseMainWindow()
      if (-not $p.WaitForExit(4000)) { $p.Kill($true); [void]$p.WaitForExit(4000) }
    }
    $p.Dispose()
  }
  Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue
}
