# Deploys the Smartfinch binary to a Raspberry Pi and installs/enables
# smartfinch.service (also works for the first deploy on a fresh Pi). The
# BirdNET sidecar is a separate one-time install (venv, model, unit; see
# documentation/deployment.md); once it is there, every deploy also updates
# its script and restarts it when the script changed.
# Usage (all parameters optional, shown with their defaults):
#   powershell -ExecutionPolicy Bypass -File .\deploy\deploy-pi.ps1 -PiHost raspberrypi.local -PiUser admin
#
# NOTE: parameters are NAMED-ONLY (CmdletBinding). Copying usage lines with
# square brackets, e.g. "[-PiHost raspberrypi.local]", fails fast with a
# binding error instead of silently deploying against a mangled hostname.
[CmdletBinding()]
param(
    [string]$PiUser = "admin",
    [string]$PiHost = "raspberrypi.local",
    [string]$Image = "smartfinch-pi-build",
    [string]$Output = "app-arm64",
    [string]$RemoteUploadPath = "/tmp/smartfinch.new",
    [string]$InstallPath = "/opt/smartfinch/smartfinch",
    [string]$Service = "smartfinch.service"
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Assert-Command([string]$Name) {
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        throw "Required command not found: $Name"
    }
}

# Guards against usage-notation copy-paste ("[-PiHost host]") and other
# values that can never be a valid host/user/image name.
function Assert-SaneValue([string]$Name, [string]$Value) {
    if ($Value -match '[\[\]\s]' -or [string]::IsNullOrWhiteSpace($Value)) {
        throw ("Parameter -$Name has invalid value '$Value'. " +
            "Square brackets in documented usage lines mark OPTIONAL parts - do not copy them literally. " +
            "Example: .\deploy\deploy-pi.ps1 -PiHost raspberrypi.local -PiUser admin")
    }
}

# Runs a native command and fails the deploy if its exit code is non-zero.
# $ErrorActionPreference = "Stop" does NOT cover native exit codes in Windows
# PowerShell - without this check the script would print "Deploy completed."
# even after scp/ssh failures.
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

# Runs a multi-line shell script on the Pi. The script travels base64-encoded:
# Windows PowerShell 5.1 mangles embedded double quotes when passing arguments
# to native commands (ssh), which silently strips quoting inside the remote
# script. Base64 is immune to every quoting layer in between.
# -t allocates a terminal so sudo can ask for the password of a deploy user
# without NOPASSWD ("a terminal is required to read the password" otherwise);
# sudo caches it for the rest of the session, so one prompt per script.
function Invoke-RemoteScript([string]$Description, [string]$SshTarget, [string]$ScriptText) {
    $b64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($ScriptText))
    Invoke-Native $Description { ssh -t $SshTarget "echo $b64 | base64 -d | bash" }
}

Assert-SaneValue "PiUser" $PiUser
Assert-SaneValue "PiHost" $PiHost
Assert-SaneValue "Image" $Image
Assert-SaneValue "Output" $Output

Assert-Command "docker"
Assert-Command "scp"
Assert-Command "ssh"

$target = "$PiUser@$PiHost"
$containerName = "smartfinch-pi-out-" + [guid]::NewGuid().ToString("N")
$outputPath = Join-Path (Get-Location) $Output
$unitPath = Join-Path $PSScriptRoot "systemd\smartfinch.service"
if (-not (Test-Path $unitPath)) {
    throw "Unit file not found: $unitPath"
}
# Swaps the binary for an update from the UI (F-39); installed, not enabled.
$updateUnitPath = Join-Path $PSScriptRoot "systemd\smartfinch-update.service"
if (-not (Test-Path $updateUnitPath)) {
    throw "Unit file not found: $updateUnitPath"
}
# Reset file on the boot partition for a forgotten settings password (F-72);
# installed and enabled, it does nothing without the file.
$resetUnitPath = Join-Path $PSScriptRoot "systemd\smartfinch-reset.service"
if (-not (Test-Path $resetUnitPath)) {
    throw "Unit file not found: $resetUnitPath"
}
# Host tuning (swap on low memory, WLAN power saving off, WLAN watchdog) runs
# on every deploy; the script is idempotent. Like the sidecar it is too large
# for the base64 install script (Windows command-line limit), so it gets its
# own scp.
$tunePath = Join-Path $PSScriptRoot "tune-host.sh"
if (-not (Test-Path $tunePath)) {
    throw "Host tuning script not found: $tunePath"
}
$tuneUploadPath = "/tmp/smartfinch-tune-host.sh"
# DNS-SD record (F-55) and captive portal DNS of the hotspot (F-02), as in
# install-smartfinch.sh.
$avahiPath = Join-Path $PSScriptRoot "avahi\smartfinch-http.service"
$captivePath = Join-Path $PSScriptRoot "networkmanager\smartfinch-captive.conf"
# Sidecar script (spectrogram rendering, /species): it changes with the app,
# so it travels with every deploy. Too large for the base64 install script
# (Windows command-line limit), so it gets its own scp.
$sidecarPath = Join-Path $PSScriptRoot "birdnet\birdnet_server.py"
$sidecarUploadPath = "/tmp/birdnet_server.py.new"
foreach ($path in @($avahiPath, $captivePath, $sidecarPath)) {
    if (-not (Test-Path $path)) {
        throw "Deploy file not found: $path"
    }
}

# Build version shown in the app (settings -> system status): commit plus
# "-dirty" for uncommitted changes, so a device always tells which code runs.
$version = "dev"
if (Get-Command git -ErrorAction SilentlyContinue) {
    $described = git describe --always --dirty 2>$null
    if ($LASTEXITCODE -eq 0 -and $described) { $version = "$described".Trim() }
}
Assert-SaneValue "Version" $version

Run-Step "Build arm64 image ($version)" {
    Invoke-Native "docker build" {
        docker build --build-arg TARGETOS=linux --build-arg TARGETARCH=arm64 --build-arg VERSION=$version -t $Image .
    }
}

Run-Step "Extract binary from image" {
    Invoke-Native "docker create" { docker create --name $containerName $Image | Out-Null }
    try {
        Invoke-Native "docker cp" { docker cp "${containerName}:/out/app" $outputPath }
    }
    finally {
        docker rm $containerName | Out-Null
    }
}

Run-Step "Upload binary to Pi" {
    Invoke-Native "scp upload to $target" { scp $outputPath "${target}:$RemoteUploadPath" }
}

# Uploads a text file with LF line endings: a checkout with CRLF would break
# shell scripts and make the sidecar differ from the installed one on every
# deploy (needless restart).
function Send-LfFile([string]$Description, [string]$LocalPath, [string]$RemotePath) {
    $tmp = [IO.Path]::GetTempFileName()
    try {
        $text = [IO.File]::ReadAllText($LocalPath).Replace("`r", "")
        [IO.File]::WriteAllText($tmp, $text, (New-Object Text.UTF8Encoding $false))
        Invoke-Native $Description { scp $tmp "${target}:$RemotePath" }
    }
    finally {
        Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue
    }
}

Run-Step "Upload BirdNET sidecar script to Pi" {
    Send-LfFile "scp sidecar upload to $target" $sidecarPath $sidecarUploadPath
}

Run-Step "Upload host tuning script to Pi" {
    Send-LfFile "scp tune-host.sh upload to $target" $tunePath $tuneUploadPath
}

# The unit file travels base64-encoded inside the install script (no extra
# scp/password prompt). Installing it on every deploy keeps the Pi in sync
# with the repo and makes the first deploy on a fresh Pi work: without the
# unit, "systemctl restart" fails with "Unit smartfinch.service not found".
$unitText = [IO.File]::ReadAllText($unitPath).Replace("`r", "")
$unitB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($unitText))
$updateUnitB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([IO.File]::ReadAllText($updateUnitPath).Replace("`r", "")))
$resetUnitB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([IO.File]::ReadAllText($resetUnitPath).Replace("`r", "")))
$avahiB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([IO.File]::ReadAllText($avahiPath).Replace("`r", "")))
$captiveB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([IO.File]::ReadAllText($captivePath).Replace("`r", "")))

$remoteInstallScript = @'
set -eu
sudo install -d -o root -g root -m 0755 /opt/smartfinch
# Must exist before start: the unit lists it in ReadWritePaths (226/NAMESPACE otherwise).
sudo install -d -o root -g root -m 0750 /var/lib/smartfinch
sudo install -o root -g root -m 0755 '__REMOTE_UPLOAD_PATH__' '__INSTALL_PATH__'
sudo rm -f '__REMOTE_UPLOAD_PATH__'
unit_tmp=$(mktemp)
echo '__UNIT_B64__' | base64 -d > "$unit_tmp"
sudo install -o root -g root -m 0644 "$unit_tmp" '/etc/systemd/system/__SERVICE__'
echo '__UPDATE_UNIT_B64__' | base64 -d > "$unit_tmp"
sudo install -o root -g root -m 0644 "$unit_tmp" /etc/systemd/system/smartfinch-update.service
echo '__RESET_UNIT_B64__' | base64 -d > "$unit_tmp"
sudo install -o root -g root -m 0644 "$unit_tmp" /etc/systemd/system/smartfinch-reset.service
rm -f "$unit_tmp"
# Best effort: a tuning problem must not block the deploy.
sudo sh '__TUNE_UPLOAD_PATH__' || echo "WARN: host tuning failed - see messages above" >&2
rm -f '__TUNE_UPLOAD_PATH__'
file_tmp=$(mktemp)
echo '__AVAHI_B64__' | base64 -d > "$file_tmp"
sudo install -d -o root -g root -m 0755 /etc/avahi/services
sudo install -o root -g root -m 0644 "$file_tmp" /etc/avahi/services/smartfinch-http.service
echo '__CAPTIVE_B64__' | base64 -d > "$file_tmp"
sudo install -d -o root -g root -m 0755 /etc/NetworkManager/dnsmasq-shared.d
sudo install -o root -g root -m 0644 "$file_tmp" /etc/NetworkManager/dnsmasq-shared.d/smartfinch-captive.conf
rm -f "$file_tmp"
# Sidecar before the app: the app drops spectrograms of an older rendering
# style when it starts, and they must be rendered again by the new sidecar.
if [ -d /opt/smartfinch/birdnet/venv ]; then
  if cmp -s '__SIDECAR_UPLOAD_PATH__' /opt/smartfinch/birdnet/birdnet_server.py; then
    echo "BirdNET sidecar unchanged"
  else
    sudo install -o root -g root -m 0755 '__SIDECAR_UPLOAD_PATH__' /opt/smartfinch/birdnet/birdnet_server.py
    sudo systemctl restart birdnet-server.service
    echo "BirdNET sidecar updated and restarted"
  fi
else
  echo "NOTE: BirdNET sidecar not installed - one-time install, see documentation/deployment.md" >&2
fi
rm -f '__SIDECAR_UPLOAD_PATH__'
sudo systemctl daemon-reload
sudo systemctl enable '__SERVICE__' smartfinch-reset.service
sudo systemctl restart '__SERVICE__'
'@.
Replace('__SIDECAR_UPLOAD_PATH__', $sidecarUploadPath).
Replace('__REMOTE_UPLOAD_PATH__', $RemoteUploadPath).
Replace('__INSTALL_PATH__', $InstallPath).
Replace('__SERVICE__', $Service).
Replace('__UNIT_B64__', $unitB64).
Replace('__UPDATE_UNIT_B64__', $updateUnitB64).
Replace('__RESET_UNIT_B64__', $resetUnitB64).
Replace('__TUNE_UPLOAD_PATH__', $tuneUploadPath).
Replace('__AVAHI_B64__', $avahiB64).
Replace('__CAPTIVE_B64__', $captiveB64).
Replace("`r", "") # CRLF guard: \r in the remote script breaks the Pi shell ("set -eu\r")

Run-Step "Install and restart service on Pi" {
    Invoke-RemoteScript "ssh install on $target" $target $remoteInstallScript
}

$remoteVerifyScript = @'
set -eu
sudo systemctl --no-pager --full status '__SERVICE__'
pid=$(pgrep -xo smartfinch || true)
if [ -z "$pid" ]; then
  echo "ERROR: smartfinch process not running"
  exit 1
fi
# sudo: /proc/<pid>/exe of the root-owned service is not readable as the
# deploy user (EACCES) - without sudo, set -e aborts here silently.
exe=$(sudo readlink -f /proc/$pid/exe)
echo "running binary: $exe"
if [ "$exe" != '__INSTALL_PATH__' ]; then
  echo "ERROR: unexpected binary path (wanted __INSTALL_PATH__)"
  exit 1
fi
'@.
Replace('__SERVICE__', $Service).
Replace('__INSTALL_PATH__', $InstallPath).
Replace("`r", "") # CRLF guard, see above

Run-Step "Verify running binary path" {
    Invoke-RemoteScript "ssh verify on $target" $target $remoteVerifyScript
}

Write-Host "Deploy completed."
