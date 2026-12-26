<#
.SYNOPSIS
Installs a UNCLI build on this PC and starts UNCLI again, from inside UNCLI
or away from the desk (decision 0024).

.DESCRIPTION
UNCLI runs its CLIs in a job that ends with it, and the installer quits
UNCLI before replacing it, so nothing started from a session survives the
install. This script copies the installer and itself to
%LOCALAPPDATA%\UNCLI\update and hands over to a Windows scheduled task
("UNCLI update", the user's own, no administrator), which runs outside
UNCLI. Where Windows won't let the user register a task (a work PC's
policy, say), it starts the same copy through WMI instead, which is
outside UNCLI too. Either way, that copy:

  1. installs silently (per-user, so no UAC prompt);
  2. waits for every running UNCLI to exit;
  3. starts the newly installed UNCLI, and waits for it to say it's up
     (ready.json), and that paired devices can reach it if they could reach
     the one before (decision 0053);
  4. if it doesn't, puts the previous one back, starts that, and leaves
     word of it (went-back.json) for UNCLI to show;
  5. if the install failed, starts whichever UNCLI is installed (the
     per-user one, else an older one in Program Files), so a PC reached
     from a phone is never left without it.

Everything is logged to %LOCALAPPDATA%\UNCLI\update\update.log. Remote
access is a saved setting, so paired devices reconnect once UNCLI is back.

UNCLI embeds this script and runs it itself for Update now, with a release
it downloaded and checked (internal/update, decision 0025); npm run
install-build runs it on a local build.

.PARAMETER Installer
The installer to run. Default: app\build\bin\uncli-amd64-installer.exe,
the one `wails build -nsis` (and publish-build.mjs) leaves.

.PARAMETER Delay
Seconds the task waits before installing (default 20): long enough for a
session that ran this to finish its reply before UNCLI quits. Update now
in UNCLI passes a few seconds, as nothing waits on it.

.PARAMETER DryRun
Do everything except install, quit or start UNCLI: the task runs, logs
what it would do, and exits. To check the task works.

.EXAMPLE
npm run install-build   (from the repository root)
#>
param(
  [string]$Installer = (Join-Path $PSScriptRoot '..\..\build\bin\uncli-amd64-installer.exe'),
  [int]$Delay = 20,
  [switch]$DryRun,
  [string]$Version = '', # the version being installed, to name if it's undone
  [switch]$Run, # internal: set when the scheduled task runs this copy
  # Internal, for the script's own test: the program's name, and seconds to wait.
  [string]$Name = 'uncli',
  [int]$ReadyWait = 120,
  [int]$UpWait = 20
)

$ErrorActionPreference = 'Stop'
$UpdateDir = Join-Path $env:LOCALAPPDATA 'UNCLI\update'
$Staged = Join-Path $UpdateDir 'uncli-setup.exe'
$StagedScript = Join-Path $UpdateDir 'install-build.ps1'
$LogFile = Join-Path $UpdateDir 'update.log'
$TaskName = 'UNCLI update'
$UserExe = Join-Path $env:LOCALAPPDATA "Programs\UNCLI\$Name.exe"
$MachineExe = Join-Path $env:ProgramFiles "Good Egg Software\UNCLI\$Name.exe"
$PreviousExe = Join-Path $UpdateDir 'previous\uncli.exe'
$ReadyFile = Join-Path $UpdateDir 'ready.json'
$WentBackFile = Join-Path $UpdateDir 'went-back.json'

function Log([string]$msg) {
  $line = '{0}  {1}' -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $msg
  # Something else may be reading the log (an editor, a virus scanner):
  # tried again for a moment, then left out. It never stops an update.
  foreach ($try in 1..10) {
    try { Add-Content -Path $LogFile -Value $line -Encoding UTF8 -ErrorAction Stop; break }
    catch { Start-Sleep -Milliseconds 50 }
  }
  Write-Host $line
}

function Get-Uncli { @(Get-Process -Name $Name -ErrorAction SilentlyContinue) }

# Wait-NoUncli waits up to $seconds for every UNCLI to exit; true once none runs.
function Wait-NoUncli([int]$seconds) {
  $deadline = (Get-Date).AddSeconds($seconds)
  while ((Get-Uncli).Count -gt 0) {
    if ((Get-Date) -gt $deadline) { return $false }
    Start-Sleep -Milliseconds 500
  }
  return $true
}

# Read-Ready is what a running UNCLI last said of itself, or null.
function Read-Ready {
  try { Get-Content -Raw -Path $ReadyFile -ErrorAction Stop | ConvertFrom-Json } catch { $null }
}

# Test-SaysReady: whether exe is a version that says when it's up. One from
# before that (an old build, installed by hand) only has to keep running.
function Test-SaysReady([string]$exe) {
  try { [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($exe)).Contains('ready.json') } catch { $true }
}

# Start-Uncli starts exe and says how it went: '' when it's up. A new
# version has to say so itself ($proof), and that paired devices can reach
# it if $reachable; one that was here before only has to keep running (it
# stays in the tray, so a live process means it's up).
function Start-Uncli([string]$exe, [bool]$proof, [bool]$reachable) {
  if (-not (Test-Path $exe)) { Log "Not there: $exe"; return 'exited' }
  Log "Starting $exe"
  Remove-Item $ReadyFile -Force -ErrorAction SilentlyContinue
  try {
    Start-Process -FilePath $exe -WorkingDirectory (Split-Path $exe) | Out-Null
  } catch {
    Log "Couldn't start it: $($_.Exception.Message)"
    return 'exited'
  }
  $began = Get-Date
  $said = $null
  while ($true) {
    Start-Sleep -Milliseconds 500
    $up = @(Get-Uncli | Where-Object { $_.Path -eq $exe })
    $after = ((Get-Date) - $began).TotalSeconds
    if ($up.Count -eq 0) {
      if ($after -lt 5) { continue } # not there yet
      Log 'It exited again.'
      return 'exited'
    }
    if (-not $proof) {
      if ($after -ge $UpWait) { Log "Running (pid $($up[0].Id))."; return '' }
      continue
    }
    $r = Read-Ready
    if ($r -and ($up.Id -contains $r.pid)) {
      $said = $r
      if ($r.reachable -or -not $reachable) { Log "Up (pid $($r.pid), reachable by paired devices: $($r.reachable))."; return '' }
    }
    if ($after -ge $ReadyWait) {
      if ($said) { Log "It's up, but paired devices can't reach it, as they could before."; return 'unreachable' }
      Log "It's running, but hasn't said it's up in $ReadyWait seconds."
      return 'silent'
    }
  }
}

# Undo-Update puts the previous version back and starts it: true once it's up.
function Undo-Update([string]$why) {
  if (-not (Test-Path $PreviousExe)) { Log 'No previous version kept to go back to.'; return $false }
  Log "Going back to the previous version ($why)."
  # The one that doesn't work is asked to quit, then stopped: it's the one
  # this script started. Its data is saved as it goes.
  if (@(Get-Uncli | Where-Object { $_.Path -eq $UserExe }).Count -gt 0) {
    try { Start-Process -FilePath $UserExe -ArgumentList '--quit' | Out-Null } catch { Log "Couldn't ask it to quit: $($_.Exception.Message)" }
    if (-not (Wait-NoUncli 15)) {
      Get-Uncli | Where-Object { $_.Path -eq $UserExe } | Stop-Process -Force -ErrorAction SilentlyContinue
      [void](Wait-NoUncli 15)
    }
  }
  $copied = $false
  foreach ($i in 1..20) { # Windows can hold the file for a moment after it ends
    try { Copy-Item -Path $PreviousExe -Destination $UserExe -Force -ErrorAction Stop; $copied = $true; break } catch { $err = $_.Exception.Message; Start-Sleep -Milliseconds 500 }
  }
  if (-not $copied) { Log "Couldn't put it back: $err"; return $false }
  $note = @{ version = $Version; why = $why; at = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ') } | ConvertTo-Json -Compress
  [IO.File]::WriteAllText($WentBackFile, $note) # UTF-8 without a mark, for Go
  return ((Start-Uncli $UserExe $false $false) -eq '')
}

if ($Run) {
  # In the scheduled task, outside UNCLI.
  try {
    Log '--- update starts'
    Start-Sleep -Seconds $Delay # let the session that asked finish saying so before UNCLI quits
    $before = Get-Uncli
    Log ('Running now: ' + (($before | ForEach-Object { "$($_.Id) $($_.Path)" }) -join '; '))
    if ($DryRun) {
      Log "Dry run: would install $Staged silently, wait for UNCLI to exit, then start $UserExe (or $MachineExe)."
      Log '--- dry run done'
      exit 0
    }

    # What to go back to, and whether paired devices can reach it now.
    Remove-Item $WentBackFile -Force -ErrorAction SilentlyContinue
    Remove-Item $PreviousExe -Force -ErrorAction SilentlyContinue
    $was = Read-Ready
    $reachable = [bool]($was -and $was.reachable -and ($before.Id -contains $was.pid))
    if (Test-Path $UserExe) {
      try {
        New-Item -ItemType Directory -Force -Path (Split-Path $PreviousExe) | Out-Null
        Copy-Item -Path $UserExe -Destination $PreviousExe -Force
        Log "Kept the installed version, reachable by paired devices: $reachable"
      } catch { Log "Couldn't keep the installed version: $($_.Exception.Message)" }
    }

    $code = -1
    try {
      Log "Installing $Staged"
      $p = Start-Process -FilePath $Staged -ArgumentList '/S' -PassThru
      if ($p.WaitForExit(600000)) { $code = $p.ExitCode } else { Log 'The installer is still running after 10 minutes; going on.' }
      Log "Installer exit code: $code"
    } catch {
      Log "The installer couldn't run: $($_.Exception.Message)"
    }

    if (-not (Wait-NoUncli 90)) {
      # It didn't quit (or the install never started): it's still running, so
      # the PC is still reachable. Starting another would only hand over to it.
      $left = Get-Uncli
      Log ('UNCLI is still running, so it was left as it is: ' + (($left | ForEach-Object { "$($_.Id) $($_.Path)" }) -join '; '))
      Log '--- update done (not restarted)'
      exit 1
    }
    Log 'No UNCLI running.'

    if ($code -eq 0) {
      $why = Start-Uncli $UserExe (Test-SaysReady $UserExe) $reachable
      if ($why -eq '') { Log '--- update done'; exit 0 }
      if (Undo-Update $why) { Log '--- update undone: the previous version is running'; exit 4 }
    }
    foreach ($exe in @($UserExe, $MachineExe)) {
      if ((Get-Uncli).Count -gt 0) { Log 'UNCLI is running.'; break }
      if ((Start-Uncli $exe $false $false) -eq '') { Log '--- update done'; exit 0 }
    }
    Log '--- update done, but no UNCLI could be started'
    exit 2
  } catch {
    Log "Failed: $($_.Exception.Message)"
    # Whatever went wrong, don't leave the PC without UNCLI.
    if ((Get-Uncli).Count -eq 0 -and -not $DryRun) {
      foreach ($exe in @($UserExe, $MachineExe)) { if ((Start-Uncli $exe $false $false) -eq '') { break } }
    }
    exit 3
  }
}

# Started by hand (or by a session): stage, then hand over to the task.
$Installer = [IO.Path]::GetFullPath($Installer)
if (-not (Test-Path $Installer)) { throw "No installer at $Installer. Build one first (npm run build, or node scripts/publish-build.mjs)." }
New-Item -ItemType Directory -Force -Path $UpdateDir | Out-Null
# The app runs its own copy from $UpdateDir (Settings, Update now): nothing
# is copied onto itself.
if (-not $DryRun -and $Installer -ne $Staged) { Copy-Item -Path $Installer -Destination $Staged -Force }
if ($PSCommandPath -ne $StagedScript) { Copy-Item -Path $PSCommandPath -Destination $StagedScript -Force }
$hash = (Get-FileHash -Path $Installer -Algorithm SHA256).Hash.ToLower()

$taskArgs = "-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File `"$StagedScript`" -Run"
$taskArgs += " -Delay $Delay"
if ($Version -match '^[0-9A-Za-z.+-]+$') { $taskArgs += " -Version $Version" }
if ($DryRun) { $taskArgs += ' -DryRun' }
$how = $null
try {
  $action = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument $taskArgs -WorkingDirectory $UpdateDir
  $principal = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive -RunLevel Limited
  $settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable -ExecutionTimeLimit (New-TimeSpan -Minutes 30) -MultipleInstances IgnoreNew
  Register-ScheduledTask -TaskName $TaskName -Action $action -Principal $principal -Settings $settings -Description 'Installs a UNCLI build and starts UNCLI again (install-build.ps1).' -Force -ErrorAction Stop | Out-Null
  Start-ScheduledTask -TaskName $TaskName -ErrorAction Stop
  $how = "the '$TaskName' task"
} catch {
  # Some PCs (work ones, mostly) don't let a user register a task: policy, or
  # a task of that name left by an administrator. WMI starts the same copy
  # instead; its process is created by the WMI service, not by UNCLI, so it's
  # outside UNCLI's job too and outlives UNCLI quitting.
  $taskError = $_.Exception.Message
  $startup = New-CimInstance -ClassName Win32_ProcessStartup -ClientOnly -Property @{ ShowWindow = [uint16]0 }
  $r = Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{
    CommandLine = "powershell.exe $taskArgs"
    CurrentDirectory = $UpdateDir
    ProcessStartupInformation = $startup
  }
  if ($r.ReturnValue -ne 0) { throw "Couldn't start the update: Windows refused the '$TaskName' task ($taskError), and starting it directly failed too (Win32_Process.Create returned $($r.ReturnValue))." }
  $how = "the update (pid $($r.ProcessId); the '$TaskName' task was refused: $taskError)"
}

$mode = if ($DryRun) { 'dry run' } else { 'install' }
Write-Host "Started $how ($mode) for $Installer"
Write-Host "sha256 $hash"
Write-Host "UNCLI quits in about $Delay seconds and comes back about half a minute after that. Log: $LogFile"
