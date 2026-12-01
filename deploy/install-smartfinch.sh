#!/usr/bin/env sh
# Installs or updates the Smartfinch app (binary, smartfinch.service, the
# update unit, host tuning). Paths are relative to this script, so it runs from the repo
# (sudo ./deploy/install-smartfinch.sh ./app-arm64) and from the release
# bundle that install.sh unpacks.
#
# Environment:
#   SMARTFINCH_TUNE_HOST=0     skip tune-host.sh (the caller runs it)
#   SMARTFINCH_IMAGE_BUILD=1   SD image build: enable the service, start nothing
set -eu

if [ "$(id -u)" -ne 0 ]; then
  echo "Run as root: sudo $0 ./app-arm64" >&2
  exit 1
fi

binary="${1:-./app-arm64}"
if [ ! -f "$binary" ]; then
  echo "Binary not found: $binary" >&2
  exit 1
fi

script_dir="$(dirname "$0")"
image_build="${SMARTFINCH_IMAGE_BUILD:-0}"

install -d -o root -g root -m 0755 /opt/smartfinch
install -d -o root -g root -m 0750 /var/lib/smartfinch
install -o root -g root -m 0755 "$binary" /opt/smartfinch/smartfinch
install -o root -g root -m 0644 "$script_dir/systemd/smartfinch.service" /etc/systemd/system/smartfinch.service
# Swaps the binary for an update from the UI (F-39); started by the service
# on request only, so it is installed but not enabled.
install -o root -g root -m 0644 "$script_dir/systemd/smartfinch-update.service" /etc/systemd/system/smartfinch-update.service
# Forgotten settings password (F-72): a file "smartfinch-reset" on the boot
# partition switches the protection off at the next start. Enabled below; it
# does nothing while there is no such file.
install -o root -g root -m 0644 "$script_dir/systemd/smartfinch-reset.service" /etc/systemd/system/smartfinch-reset.service
# On the device as well: the SD image runs it on first boot, and settings can
# be changed later without the repo (sudo sh /opt/smartfinch/tune-host.sh).
install -o root -g root -m 0755 "$script_dir/tune-host.sh" /opt/smartfinch/tune-host.sh

# --- Discovery (F-55) and captive portal (F-02) --------------------------------
# DNS-SD record of the web app; avahi-daemon loads new service files by itself.
install -d -o root -g root -m 0755 /etc/avahi/services
install -o root -g root -m 0644 "$script_dir/avahi/smartfinch-http.service" /etc/avahi/services/smartfinch-http.service
# Every name resolves to the device inside its hotspot (NetworkManager's
# dnsmasq for shared connections only); applies the next time the hotspot
# starts.
install -d -o root -g root -m 0755 /etc/NetworkManager/dnsmasq-shared.d
install -o root -g root -m 0644 "$script_dir/networkmanager/smartfinch-captive.conf" /etc/NetworkManager/dnsmasq-shared.d/smartfinch-captive.conf

# --- Time strategy (F-37): the Pi has no RTC ---------------------------------
# fake-hwclock restores the last known time at boot (prevents 1970/random
# clocks after an offline power cycle); systemd-timesyncd corrects via NTP
# whenever internet is available. Both best effort - Raspberry Pi OS usually
# ships fake-hwclock preinstalled. In an image build "save" stores the build
# time, so a new device starts with that instead of 1970.
if command -v fake-hwclock >/dev/null 2>&1; then
  systemctl enable --now fake-hwclock 2>/dev/null || true
  fake-hwclock save || true
elif command -v apt-get >/dev/null 2>&1; then
  apt-get install -y fake-hwclock || echo "WARN: fake-hwclock unavailable - clock will reset on power loss without internet" >&2
fi
if [ "$image_build" != "1" ] && command -v timedatectl >/dev/null 2>&1; then
  timedatectl set-ntp true 2>/dev/null || true
fi

# --- Host tuning: swap on low memory, WLAN power saving off, WLAN watchdog ---
# Best effort: a tuning problem must not block the app install. Needs the
# running system, so an image build leaves it to the first boot.
if [ "$image_build" != "1" ] && [ "${SMARTFINCH_TUNE_HOST:-1}" != "0" ]; then
  sh "$script_dir/tune-host.sh" || echo "WARN: host tuning failed - see messages above" >&2
fi

systemctl daemon-reload
systemctl enable smartfinch.service smartfinch-reset.service
if [ "$image_build" = "1" ]; then
  exit 0
fi
systemctl restart smartfinch.service
# Informational: a failed start shows here and must not abort a caller that
# still has the sidecar to install.
systemctl status --no-pager smartfinch.service || true
