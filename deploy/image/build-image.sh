#!/usr/bin/env sh
# Builds the Smartfinch SD image (F-71): Raspberry Pi OS Lite 64-bit (pinned
# in base-image.env) with the release from <release-dir> installed by its
# install.sh. Flashed with Raspberry Pi Imager, a device boots without
# keyboard, screen or SSH into the hotspot with the setup wizard (F-01/F-02),
# reachable as http://smartfinch-pi.local.
#
# Nothing device-specific goes into the image: no SSH host keys, machine-id
# as in the base image, no config or database. SSH stays off and has no
# default password, as in Raspberry Pi OS itself. Swap, WLAN power saving and
# the WLAN watchdog follow on first boot (smartfinch-firstboot.service).
#
# Runs as root on Linux with util-linux (losetup, partx, sfdisk), e2fsprogs,
# curl and xz; no udev needed, so a privileged container works too. On a
# non-ARM host the arm64 chroot needs qemu-user-static registered with binfmt
# (CI: docker/setup-qemu-action).
#
# Usage: sudo sh deploy/image/build-image.sh <release-dir> <out.img>
#   <release-dir> as written by deploy/release/package.sh
# Environment:
#   SMARTFINCH_BASE_IMAGE=/file.img.xz  base image already downloaded (still
#                                       checked against base-image.env)
#   SMARTFINCH_WIFI_COUNTRY=DE          WLAN country (regulatory domain)
#   SMARTFINCH_IMAGE_GROW_MB=2048       extra space: app, sidecar, swap file
set -eu

release="${1:?usage: build-image.sh <release-dir> <out.img>}"
out="${2:?usage: build-image.sh <release-dir> <out.img>}"
script_dir="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=base-image.env
. "$script_dir/base-image.env"
wifi_country="${SMARTFINCH_WIFI_COUNTRY:-DE}"
grow_mb="${SMARTFINCH_IMAGE_GROW_MB:-2048}"
# Same as config.DefaultHostname: the wizard proposes the configured name, so
# any other value here would be renamed again when the setup completes.
hostname="smartfinch-pi"
base="${SMARTFINCH_BASE_IMAGE:-$(dirname "$out")/$(basename "$BASE_IMAGE_URL")}"
release_files="install.sh SHA256SUMS smartfinch-linux-arm64 smartfinch-deploy.tar.gz birdnet-model-v2.4.tar.gz"

die() {
  echo "ERROR: $*" >&2
  exit 1
}

[ "$(id -u)" -eq 0 ] || die "run as root"
case "$wifi_country" in
  [A-Z][A-Z]) ;;
  *) die "SMARTFINCH_WIFI_COUNTRY must be two capital letters (e.g. DE), got '$wifi_country'" ;;
esac
case "$grow_mb" in
  '' | *[!0-9]*) die "SMARTFINCH_IMAGE_GROW_MB must be a number" ;;
esac
for f in $release_files; do
  [ -f "$release/$f" ] || die "$f missing in $release (build it with deploy/release/package.sh)"
done
if [ "$(uname -m)" != "aarch64" ] && [ ! -e /proc/sys/fs/binfmt_misc/qemu-aarch64 ]; then
  die "no binfmt handler for aarch64 - install qemu-user-static"
fi

if [ ! -f "$base" ]; then
  echo "==> Downloading $BASE_IMAGE_URL"
  curl -fsSL --retry 3 -o "$base" "$BASE_IMAGE_URL"
fi
echo "$BASE_IMAGE_SHA256  $base" | sha256sum -c -

echo "==> Unpacking the base image, growing it by $grow_mb MB"
xz -dc "$base" > "$out"
truncate -s "+${grow_mb}M" "$out"
# Partition 2 (root) up to the new end; the first boot still grows it to
# the size of the card.
echo ", +" | sfdisk --quiet --no-reread --no-tell-kernel -N 2 "$out"

root=$(mktemp -d)
saved=$(mktemp -d)
boot_loop=""
root_loop=""
cleanup() {
  umount -R "$root" 2>/dev/null || true
  for dev in $boot_loop $root_loop; do
    losetup -d "$dev" || true
  done
  rmdir "$root" 2>/dev/null || true
  rm -rf "$saved"
}
trap cleanup EXIT

# partition_loop <n>: one loop device per partition, by offset. losetup -P
# would need udev to create the partition nodes.
partition_loop() {
  # shellcheck disable=SC2046 # START and SECTORS as two arguments
  set -- $(partx -g -o START,SECTORS -n "$1" "$out")
  losetup --find --show --offset $(($1 * 512)) --sizelimit $(($2 * 512)) "$out"
}
boot_loop=$(partition_loop 1)
root_loop=$(partition_loop 2)
# Exit code 1 means "errors corrected", which is fine before a resize.
e2fsck -fp "$root_loop" || [ $? -le 1 ]
resize2fs "$root_loop"

mount "$root_loop" "$root"
[ -d "$root/boot/firmware" ] || die "no /boot/firmware - base image older than Bookworm?"
mount "$boot_loop" "$root/boot/firmware"
mount --bind /dev "$root/dev"
mount --bind /dev/pts "$root/dev/pts"
mount -t proc proc "$root/proc"
mount -t sysfs sysfs "$root/sys"

# Device identity as in the base image; whatever package scripts create in
# the chroot is discarded below.
for f in etc/machine-id var/lib/dbus/machine-id; do
  if [ -e "$root/$f" ] || [ -L "$root/$f" ]; then
    mkdir -p "$saved/$(dirname "$f")"
    cp -a "$root/$f" "$saved/$f"
  fi
done

# DNS for apt and pip inside the chroot; no service starts from package
# scripts.
resolv="$root/etc/resolv.conf"
if [ -e "$resolv" ] || [ -L "$resolv" ]; then
  mv "$resolv" "$resolv.smartfinch-build"
fi
cp -L /etc/resolv.conf "$resolv"
printf '#!/bin/sh\nexit 101\n' > "$root/usr/sbin/policy-rc.d"
chmod 0755 "$root/usr/sbin/policy-rc.d"

echo "==> Installing Smartfinch in the image"
mkdir -p "$root/tmp/smartfinch-release"
for f in $release_files; do
  cp "$release/$f" "$root/tmp/smartfinch-release/"
done
chroot "$root" /usr/bin/env -i \
  PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
  HOME=/root LANG=C.UTF-8 PIP_NO_CACHE_DIR=1 \
  SMARTFINCH_IMAGE_BUILD=1 SMARTFINCH_RELEASE_DIR=/tmp/smartfinch-release \
  sh /tmp/smartfinch-release/install.sh

install -m 0755 "$script_dir/smartfinch-firstboot.sh" "$root/usr/local/sbin/smartfinch-firstboot"
install -m 0644 "$script_dir/smartfinch-firstboot.service" "$root/etc/systemd/system/smartfinch-firstboot.service"
chroot "$root" systemctl enable smartfinch-firstboot.service

echo "==> WLAN country $wifi_country, WLAN on"
# What raspi-config does offline when a country is chosen: regulatory domain
# on the kernel command line, NetworkManager's WLAN switch on (Raspberry Pi
# OS ships it off). A country chosen in the Imager later replaces this one.
# The radio itself starts blocked on every Raspberry Pi OS boot until it was
# unblocked once (rfkill default_state=0); smartfinch-firstboot does that.
cmdline="$root/boot/firmware/cmdline.txt"
sed -i -e 's/ *cfg80211\.ieee80211_regdom=[^ ]*//g' \
  -e "1s/\$/ cfg80211.ieee80211_regdom=$wifi_country/" "$cmdline"
nm_state="$root/var/lib/NetworkManager/NetworkManager.state"
if [ ! -f "$nm_state" ]; then
  install -d -m 0700 "$(dirname "$nm_state")"
  printf '[main]\nWirelessEnabled=true\n' > "$nm_state"
elif grep -q '^WirelessEnabled=' "$nm_state"; then
  sed -i 's/^WirelessEnabled=.*/WirelessEnabled=true/' "$nm_state"
elif grep -q '^\[main\]' "$nm_state"; then
  sed -i '/^\[main\]/a WirelessEnabled=true' "$nm_state"
else
  printf '[main]\nWirelessEnabled=true\n' >> "$nm_state"
fi

echo "==> Hostname $hostname, mDNS on"
# Raspberry Pi OS ships as "raspberrypi". With the app's default name the
# device answers as http://smartfinch-pi.local from the first boot on:
# avahi-daemon announces the hostname on every interface, the hotspot
# included. The 127.0.1.1 line follows, as hostname.go does on a rename. A
# hostname set in the Imager replaces this one.
printf '%s\n' "$hostname" > "$root/etc/hostname"
hosts="$root/etc/hosts"
if grep -q '^127\.0\.1\.1[[:space:]]' "$hosts"; then
  sed -i "s/^127\.0\.1\.1[[:space:]].*/127.0.1.1\t$hostname/" "$hosts"
else
  printf '127.0.1.1\t%s\n' "$hostname" >> "$hosts"
fi
chroot "$root" systemctl enable avahi-daemon.service

echo "==> Removing build and device state"
# SSH off, as in Raspberry Pi OS: enabled only through the Imager settings or
# raspi-config, with the user's own account.
chroot "$root" systemctl disable ssh.service >/dev/null 2>&1 || true
rm -f "$root"/etc/ssh/ssh_host_*
for f in etc/machine-id var/lib/dbus/machine-id; do
  rm -f "$root/$f"
  if [ -e "$saved/$f" ] || [ -L "$saved/$f" ]; then
    cp -a "$saved/$f" "$root/$f"
  fi
done
if [ -n "$(ls -A "$root/var/lib/smartfinch")" ]; then
  die "/var/lib/smartfinch is not empty - config or database must not ship in the image"
fi
chroot "$root" apt-get clean
rm -rf "$root/tmp/smartfinch-release" "$root/root/.cache"
rm -f "$root/usr/sbin/policy-rc.d" "$resolv"
if [ -e "$resolv.smartfinch-build" ] || [ -L "$resolv.smartfinch-build" ]; then
  mv "$resolv.smartfinch-build" "$resolv"
fi

df -h "$root" "$root/boot/firmware"
sync
echo "==> Image ready: $out"
