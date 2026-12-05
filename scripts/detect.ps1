# willy detect for Windows: a read-only look at what is already installed. Prints one JSON object.
# Changes nothing. Untested on real Windows hardware so far: report problems as issues.
$ErrorActionPreference = 'SilentlyContinue'

function Tool($name) {
  $c = Get-Command $name -ErrorAction SilentlyContinue | Select-Object -First 1
  if ($c) { return $c.Source } else { return '' }
}
function Version($path) {
  if (-not $path) { return '' }
  $out = & $path --version 2>$null | Select-Object -First 1
  if ($out -match '(\d+\.\d+\.\d+)') { return $Matches[1] } else { return '' }
}

$wacli = Tool 'wacli'
$doctor = @{}
if ($wacli) {
  & $wacli --read-only doctor 2>$null | ForEach-Object {
    $f = ($_ -split '\s+', 2)
    if ($f.Count -eq 2) { $doctor[$f[0]] = $f[1].Trim() }
  }
}
$store = if ($env:WACLI_STORE_DIR) { $env:WACLI_STORE_DIR } else { Join-Path $HOME '.wacli' }
$whisper = Tool 'whisper-cli'
if (-not $whisper) { $whisper = Tool 'whisper-cpp' }
$configDir = if ($env:XDG_CONFIG_HOME) { Join-Path $env:XDG_CONFIG_HOME 'willy' } else { Join-Path $env:APPDATA 'willy' }

$result = [ordered]@{
  os         = 'windows'
  os_version = [Environment]::OSVersion.Version.ToString()
  arch       = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'x64' }
  timezone   = (Get-TimeZone).Id
  homebrew   = @{ present = $false; path = '' }
  mise       = @{ present = [bool](Tool 'mise'); path = (Tool 'mise') }
  steward    = @{ present = [bool](Tool 'steward'); path = (Tool 'steward') }
  wacli      = [ordered]@{
    present = [bool]$wacli; path = $wacli; version = (Version $wacli)
    authenticated = $doctor['AUTHENTICATED']; session_revoked = $doctor['SESSION_REVOKED']
    fts5 = $doctor['FTS5']; messages = $doctor['MESSAGES']
    store = $store; store_exists = (Test-Path $store)
  }
  claude     = @{ present = [bool](Tool 'claude'); path = (Tool 'claude'); version = (Version (Tool 'claude')) }
  local_models = @{
    ollama = [bool](Tool 'ollama'); lmstudio_cli = [bool]((Tool 'lms') -or (Test-Path (Join-Path $HOME '.lmstudio\bin\lms.exe')))
    lmstudio_app = (Test-Path (Join-Path $env:LOCALAPPDATA 'Programs\LM Studio')); llama_server = [bool](Tool 'llama-server')
  }
  ffmpeg     = @{ present = [bool](Tool 'ffmpeg'); path = (Tool 'ffmpeg') }
  whisper    = @{ present = [bool]$whisper; path = $whisper }
  willy      = @{ present = [bool](Tool 'willy'); path = (Tool 'willy'); config = (Join-Path $configDir 'config.toml'); config_exists = (Test-Path (Join-Path $configDir 'config.toml')) }
  jobs       = @{
    sync  = if (Get-ScheduledTask -TaskName 'willy-sync' -ErrorAction SilentlyContinue) { 'installed' } else { '' }
    brief = if (Get-ScheduledTask -TaskName 'willy-brief' -ErrorAction SilentlyContinue) { 'installed' } else { '' }
  }
}
$result | ConvertTo-Json -Depth 4
