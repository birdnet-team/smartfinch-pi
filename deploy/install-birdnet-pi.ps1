# Installs the BirdNET sidecar (birdnet-server.service) on a Raspberry Pi.
# One-time per device; afterwards deploy-pi.ps1 is enough for app updates.
# Usage (all parameters optional, shown with their defaults):
#   powershell -ExecutionPolicy Bypass -File .\deploy\install-birdnet-pi.ps1 -PiHost raspberrypi.local -PiUser admin
#
# Needs the BirdNET model in data\BirdNET_v2.4_tflite_fp16 (not in git).
# Two ssh connections: one upload, one install.
[CmdletBinding()]
param(
    [string]$PiUser = "admin",
    [string]$PiHost = "raspberrypi.local",
    [string]$ModelDir = "data\BirdNET_v2.4_tflite_fp16",
    [string]$Labels = "de.txt"
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Assert-Command([string]$Name) {
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        throw "Required command not found: $Name"
    }
}

function Assert-SaneValue([string]$Name, [string]$Value) {
    if ($Value -match '[\[\]\s]' -or [string]::IsNullOrWhiteSpace($Value)) {
        throw ("Parameter -$Name has invalid value '$Value'. " +
            "Square brackets in documented usage lines mark OPTIONAL parts - do not copy them literally. " +
            "Example: .\deploy\install-birdnet-pi.ps1 -PiHost raspberrypi.local -PiUser admin")
    }
}

# See deploy-pi.ps1: native exit codes are not covered by $ErrorActionPreference.
function Invoke-Native([string]$Description, [scriptblock]$Command) {
    & $Command
    if ($LASTEXITCODE -ne 0) {
        throw "$Description failed with exit code $LASTEXITCODE"
    }
}

function Run-Step([string]$Name, [scriptblock]$Action) {
    Write-Host "==> $Name"
    & $Action
}

# See deploy-pi.ps1: base64 survives PowerShell 5.1's native-argument quoting.
function Invoke-RemoteScript([string]$Description, [string]$SshTarget, [string]$ScriptText) {
    $b64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($ScriptText))
    Invoke-Native $Description { ssh $SshTarget "echo $b64 | base64 -d | bash" }
}

Assert-SaneValue "PiUser" $PiUser
Assert-SaneValue "PiHost" $PiHost
Assert-SaneValue "Labels" $Labels

Assert-Command "scp"
Assert-Command "ssh"

$target = "$PiUser@$PiHost"
$birdnetDir = Join-Path $PSScriptRoot "birdnet"
if (-not [IO.Path]::IsPathRooted($ModelDir)) {
    $ModelDir = Join-Path (Split-Path $PSScriptRoot -Parent) $ModelDir
}
$modelFile = Join-Path $ModelDir "audio-model-fp16.tflite"
$labelsFile = Join-Path $ModelDir "labels\$Labels"
foreach ($path in @($modelFile, $labelsFile)) {
    if (-not (Test-Path $path)) {
        throw "Not found: $path (the BirdNET model is not in git; copy data\BirdNET_v2.4_tflite_fp16 into the repo first)"
    }
}
# German and English species names for the app (F-31): it reads them from the
# sidecar's labels directory, independent of the label file the sidecar uses.
$nameFiles = @()
foreach ($name in @("de.txt", "en_us.txt")) {
    $path = Join-Path $ModelDir "labels\$name"
    if (Test-Path $path) {
        $nameFiles += $path
    } else {
        Write-Warning "Not found: $path - the app shows the stored species names for this language."
    }
}
# Range model for the species filter by location and season (F-32); optional.
$metaModelFile = Join-Path $ModelDir "meta-model.tflite"
if (-not (Test-Path $metaModelFile)) {
    Write-Warning "Not found: $metaModelFile - the species filter by location will be unavailable on the Pi."
    $metaModelFile = $null
}

$runId = [guid]::NewGuid().ToString("N")
$stage = Join-Path ([IO.Path]::GetTempPath()) "smartfinch-birdnet-$runId"
# Fresh directory name on the Pi: scp -r creates it, so a leftover from an
# aborted run can never end up nested inside.
$remoteDir = "/tmp/smartfinch-birdnet-$runId"

try {
    Run-Step "Stage sidecar files and model" {
        New-Item -ItemType Directory -Path (Join-Path $stage "model\labels") -Force | Out-Null
        foreach ($name in @("install-birdnet.sh", "birdnet_server.py", "birdnet-server.service")) {
            Copy-Item (Join-Path $birdnetDir $name) $stage
        }
        # Swap + WLAN tuning, run by install-birdnet.sh before pip install.
        Copy-Item (Join-Path $PSScriptRoot "tune-host.sh") $stage
        Copy-Item $modelFile (Join-Path $stage "model")
        if ($metaModelFile) { Copy-Item $metaModelFile (Join-Path $stage "model") }
        Copy-Item $labelsFile (Join-Path $stage "model\labels")
        foreach ($path in $nameFiles) { Copy-Item $path (Join-Path $stage "model\labels") -Force }
    }

    Run-Step "Upload to Pi" {
        Invoke-Native "scp upload to $target" { scp -r $stage "${target}:$remoteDir" }
    }
}
finally {
    Remove-Item -Recurse -Force $stage -ErrorAction SilentlyContinue
}

$remoteInstallScript = @'
set -eu
trap "rm -rf '__REMOTE_DIR__'" EXIT
sudo sh '__REMOTE_DIR__/install-birdnet.sh' '__REMOTE_DIR__/model'
'@.
Replace('__REMOTE_DIR__', $remoteDir).
Replace("`r", "") # CRLF guard, see deploy-pi.ps1

Run-Step "Install sidecar on Pi (pip install can take several minutes)" {
    Invoke-RemoteScript "ssh install on $target" $target $remoteInstallScript
}

Write-Host "BirdNET sidecar installed."
