#!/bin/sh
# Smartfinch Pi installer and updater (F-71). On a fresh Raspberry Pi OS
# (64 bit: Bookworm or newer; 32 bit: Bookworm only) one command installs
# everything:
#
#   curl -fsSL https://github.com/birdnet-team/smartfinch-pi/releases/latest/download/install.sh | sudo sh
#
# It downloads the release this script belongs to, checks every file against
# the release's SHA256SUMS and installs the app binary for this architecture,
# the BirdNET sidecar with model and species-name labels, the host tuning and
# both systemd services. Running it again updates them; config, database and
# clips in /var/lib/smartfinch stay untouched.
#
# Environment:
#   SMARTFINCH_RELEASE_DIR=/dir  take the release files from this directory
#                                instead of downloading them
#   SMARTFINCH_IMAGE_BUILD=1     install into an SD image (chroot): enable the
#                                services but start nothing, no host tuning
#                                (the image does that on first boot)
# Host tuning options: see tune-host.sh (SMARTFINCH_SWAP_MB etc.).
set -eu

# Filled in by deploy/release/package.sh.
version="__SMARTFINCH_VERSION__"
repo="__SMARTFINCH_REPO__"

deploy_asset="smartfinch-deploy.tar.gz"
model_asset="birdnet-model-v2.4.tar.gz"
# Runtime tools of the app (nmcli comes with the OS, see require_os) and the
# venv for the sidecar. Raspberry Pi OS Lite ships most of them. avahi-utils
# brings avahi-publish for the web name (F-55); dnsmasq-base serves DHCP and
# the captive portal DNS in the hotspot (F-02).
packages="python3-venv iw wireless-tools alsa-utils avahi-daemon avahi-utils dnsmasq-base fake-hwclock"

say() {
  echo "==> $*"
}

die() {
  echo "ERROR: $*" >&2
  exit 1
}

# Release binaries: linux/arm64 and linux/arm (GOARM=7). The userland decides,
# not the kernel: 32-bit Raspberry Pi OS on a Pi 4 runs a 64-bit kernel.
detect_arch() {
  case "$(dpkg --print-architecture 2>/dev/null || true)" in
    arm64) echo arm64 ;;
    armhf)
      if [ "$(uname -m)" = "armv6l" ]; then
        die "ARMv6 boards (Pi 1, Zero, Zero W) are not supported - use a Pi Zero 2 W, Pi 3, 4 or 5"
      fi
      echo armv7
      ;;
    *) die "unsupported system: needs Raspberry Pi OS on a Raspberry Pi (dpkg architecture arm64 or armhf)" ;;
  esac
}

# Hotspot, WLAN setup and hostname run through NetworkManager, which Raspberry
# Pi OS uses since Bookworm. Installing it here could cut off this SSH session.
require_os() {
  command -v systemctl >/dev/null 2>&1 || die "systemd not found - needs Raspberry Pi OS Bookworm or newer"
  command -v nmcli >/dev/null 2>&1 || die "NetworkManager (nmcli) not found - needs Raspberry Pi OS Bookworm or newer"
}

# require_runtime <arch>: the BirdNET sidecar needs a TFLite runtime from PyPI.
# tflite-runtime has 32-bit (armv7l) wheels only up to Python 3.11 (Bookworm),
# its successor ai-edge-litert only 64-bit ones, so 32-bit Trixie (Python 3.13)
# has none. Stop before anything is installed instead of halfway in pip with
# the app already running. install-birdnet.sh checks the same.
require_runtime() {
  [ "$1" = "armv7" ] || return 0
  if python3 -c 'import sys; sys.exit(sys.version_info < (3, 12))' 2>/dev/null; then
    die "32-bit Raspberry Pi OS with $(python3 -V 2>&1) is not supported: the BirdNET runtime has no 32-bit build for Python 3.12 or newer (Trixie). Use 64-bit Raspberry Pi OS, or 32-bit Bookworm"
  fi
}

install_packages() {
  missing=""
  for pkg in $packages; do
    if ! dpkg-query -W -f='${Status}' "$pkg" 2>/dev/null | grep -q "ok installed"; then
      missing="$missing $pkg"
    fi
  done
  [ -n "$missing" ] || return 0
  say "Installing packages:$missing"
  export DEBIAN_FRONTEND=noninteractive
  apt-get update
  # shellcheck disable=SC2086 # one argument per package
  apt-get install -y --no-install-recommends \
    -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold $missing
}

# fetch <asset>: copy or download one release file into the work directory.
fetch() {
  if [ -n "$release_dir" ]; then
    [ -f "$release_dir/$1" ] || die "$1 not found in $release_dir"
    cp "$release_dir/$1" "$work/$1"
  else
    curl -fsSL --retry 3 -o "$work/$1" "$base_url/$1" || die "download failed: $base_url/$1"
  fi
}

# verify <asset>: compare with SHA256SUMS ("*name" is the binary-mode form).
verify() {
  expected=$(awk -v f="$1" '$2 == f || $2 == "*" f { print $1 }' "$work/SHA256SUMS")
  [ -n "$expected" ] || die "$1 is not listed in SHA256SUMS"
  actual=$(sha256sum "$work/$1" | cut -d ' ' -f 1)
  [ "$actual" = "$expected" ] || die "checksum mismatch for $1 - the download is damaged or was altered"
}

report() {
  if [ "$image_build" = "1" ]; then
    say "Smartfinch $version installed into the image."
    return 0
  fi
  host=$(hostname)
  say "Smartfinch $version installed."
  echo "Open http://$host.local in a browser on the same network."
  for ip in $(hostname -I 2>/dev/null || true); do
    case "$ip" in *:*) continue ;; esac
    echo "  or http://$ip"
  done
  echo "A new device starts with the setup wizard. Run this command again to update."
}

main() {
  [ "$(id -u)" -eq 0 ] || die "run as root: curl -fsSL <release-url>/install.sh | sudo sh"
  case "$version" in
    "" | *SMARTFINCH_VERSION*) die "this is the unreleased template - use install.sh from a release" ;;
  esac
  image_build="${SMARTFINCH_IMAGE_BUILD:-0}"
  release_dir="${SMARTFINCH_RELEASE_DIR:-}"
  base_url="https://github.com/$repo/releases/download/$version"

  arch=$(detect_arch)
  require_os
  require_runtime "$arch"
  say "Smartfinch $version for $arch"
  install_packages

  # On disk, not in /tmp: /tmp is a small tmpfs on Trixie, and the model alone
  # is about 55 MB unpacked.
  work=$(mktemp -d /var/tmp/smartfinch-install.XXXXXX)
  trap 'rm -rf "$work"' EXIT

  binary="smartfinch-linux-$arch"
  if [ -n "$release_dir" ]; then
    say "Checking release files in $release_dir"
  else
    say "Downloading from $base_url"
  fi
  for asset in SHA256SUMS "$binary" "$deploy_asset" "$model_asset"; do
    fetch "$asset"
  done
  for asset in "$binary" "$deploy_asset" "$model_asset"; do
    verify "$asset"
  done
  mkdir "$work/deploy" "$work/model"
  tar -xzf "$work/$deploy_asset" -C "$work/deploy"
  tar -xzf "$work/$model_asset" -C "$work/model"

  # Host tuning once, before pip: on a Pi Zero 2 W the sidecar install needs
  # the swap. The installers below skip their own run.
  if [ "$image_build" != "1" ]; then
    say "Host tuning"
    sh "$work/deploy/tune-host.sh" || echo "WARN: host tuning failed - see messages above" >&2
  fi
  # App first: the wizard is reachable while pip installs the sidecar.
  say "Installing the app"
  SMARTFINCH_TUNE_HOST=0 sh "$work/deploy/install-smartfinch.sh" "$work/$binary"
  say "Installing the BirdNET sidecar (pip install can take several minutes)"
  SMARTFINCH_TUNE_HOST=0 sh "$work/deploy/birdnet/install-birdnet.sh" "$work/model"
  report
}

# Last line on purpose: a download cut off halfway through runs nothing.
main "$@"
