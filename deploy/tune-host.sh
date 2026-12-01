#!/usr/bin/env sh
# Host tuning for small Raspberry Pis (Zero 2 W, Pi 3): extra swap on low
# memory, WLAN power saving off and a WLAN watchdog. Called by install.sh,
# install-smartfinch.sh, install-birdnet.sh, deploy-pi.ps1 and the SD image on
# first boot (installed as /opt/smartfinch/tune-host.sh); safe to run any
# number of times.
#
# Writes its own files instead of editing distro configs with sed: the old
# BirdNET-Pi recipe (sed on /etc/dphys-swapfile, line in /etc/rc.local) broke
# whenever those files changed - Bookworm ships no rc.local, Trixie replaced
# dphys-swapfile with rpi-swap. Every step checks the live state afterwards
# and warns instead of failing silently.
#
# Overrides (environment):
#   SMARTFINCH_SWAP_MB=1024          size of the extra swap file, 0 = skip
#   SMARTFINCH_SWAP_MAX_RAM_MB=1500  only add swap below this much RAM
#   SMARTFINCH_WIFI_POWERSAVE_OFF=1  0 = leave WLAN power saving alone
#   SMARTFINCH_WIFI_WATCHDOG=1       0 = no WLAN watchdog (removes an installed one)
#   SMARTFINCH_WIFI_WATCHDOG_STALL_MIN=5  minutes without multicast before
#                                    the watchdog reassociates (minimum 3; 2 min
#                                    right after a group key rekey); still
#                                    stalled that long again: driver reload
#   SMARTFINCH_WIFI_IFACE=wlan0      interface the watchdog watches
set -eu

if [ "$(id -u)" -ne 0 ]; then
  echo "Run as root: sudo $0" >&2
  exit 1
fi

swap_mb="${SMARTFINCH_SWAP_MB:-1024}"
swap_max_ram_mb="${SMARTFINCH_SWAP_MAX_RAM_MB:-1500}"
wifi_powersave_off="${SMARTFINCH_WIFI_POWERSAVE_OFF:-1}"
wifi_watchdog="${SMARTFINCH_WIFI_WATCHDOG:-1}"
watchdog_stall_min="${SMARTFINCH_WIFI_WATCHDOG_STALL_MIN:-5}"
wifi_iface="${SMARTFINCH_WIFI_IFACE:-wlan0}"
swapfile=/var/swap.smartfinch
watchdog_bin=/usr/local/sbin/smartfinch-wifi-watchdog
watchdog_service=smartfinch-wifi-watchdog.service
watchdog_unit=/etc/systemd/system/$watchdog_service

warn() {
  echo "WARN: $*" >&2
}

# --- Swap ---------------------------------------------------------------------
# Own swap file + fstab entry: works next to dphys-swapfile (Bookworm), rpi-swap
# (Trixie) or no swap at all. Existing swap stays; ours adds to it. The 1 GB
# default covers pip install of the sidecar and the TFLite runtime on 512 MB.
mem_mb=$(awk '/^MemTotal:/ {print int($2 / 1024)}' /proc/meminfo)
if [ "$swap_mb" -le 0 ]; then
  echo "Swap: skipped (SMARTFINCH_SWAP_MB=0)"
elif [ "$mem_mb" -ge "$swap_max_ram_mb" ]; then
  echo "Swap: not needed (${mem_mb} MB RAM)"
else
  if [ ! -f "$swapfile" ]; then
    free_mb=$(df -Pm "$(dirname "$swapfile")" | awk 'NR == 2 {print $4}')
    # Keep at least 512 MB free for recordings and the database.
    if [ "$free_mb" -lt $((swap_mb + 512)) ]; then
      warn "only ${free_mb} MB free on $(dirname "$swapfile") - no swap file created"
    else
      # fallocate is fast but unsupported on some filesystems; dd always works.
      if ! fallocate -l "${swap_mb}M" "$swapfile" 2>/dev/null; then
        rm -f "$swapfile"
        dd if=/dev/zero of="$swapfile" bs=1M count="$swap_mb" status=none
      fi
      chmod 0600 "$swapfile"
      mkswap "$swapfile" >/dev/null
    fi
  fi
  if [ -f "$swapfile" ]; then
    if ! swapon --show=NAME --noheadings | grep -qx "$swapfile"; then
      swapon "$swapfile" || warn "could not enable $swapfile"
    fi
    if ! grep -q "^$swapfile[[:space:]]" /etc/fstab; then
      echo "$swapfile none swap sw 0 0" >> /etc/fstab
    fi
  fi
  if swapon --show=NAME --noheadings | grep -qx "$swapfile"; then
    echo "Swap: $swapfile active (${mem_mb} MB RAM)"
  else
    warn "swap file $swapfile is not active - installs may run out of memory"
  fi
fi

# --- WLAN power saving --------------------------------------------------------
# Power saving drops the Pi off the network after idle periods (web UI and SSH
# unreachable). A udev rule fires for every wlan interface at boot and on
# re-plug, independent of NetworkManager, dhcpcd or rc.local. The
# NetworkManager drop-in keeps NM from switching it back on per connection.
if [ "$wifi_powersave_off" = "1" ]; then
  iw_bin=$(command -v iw || true)
  if [ -z "$iw_bin" ]; then
    warn "iw not found - WLAN power saving left unchanged"
  else
    cat > /etc/udev/rules.d/70-smartfinch-wifi-powersave.rules <<EOF
# Managed by Smartfinch (deploy/tune-host.sh): WLAN power saving off.
ACTION=="add", SUBSYSTEM=="net", KERNEL=="wlan*", RUN+="$iw_bin dev %k set power_save off"
EOF
    if [ -d /etc/NetworkManager/conf.d ]; then
      cat > /etc/NetworkManager/conf.d/99-smartfinch-wifi-powersave.conf <<'EOF'
# Managed by Smartfinch (deploy/tune-host.sh): 2 = power saving off.
[connection]
wifi.powersave = 2
EOF
    fi
    found=0
    for dev in /sys/class/net/wlan*; do
      [ -e "$dev" ] || continue
      found=1
      name=$(basename "$dev")
      "$iw_bin" dev "$name" set power_save off 2>/dev/null || true
      if "$iw_bin" dev "$name" get power_save 2>/dev/null | grep -qi 'off'; then
        echo "WLAN: power saving off on $name"
      else
        warn "power saving still on for $name"
      fi
    done
    if [ "$found" -eq 0 ]; then
      echo "WLAN: no wlan interface found (rule stays in place for later)"
    fi
  fi
fi

# --- WLAN watchdog ------------------------------------------------------------
# Some Wi-Fi chip/router pairs (seen e.g. with a Telekom Speedport)
# stop delivering broadcast and multicast frames after a while: ARP and mDNS go
# unanswered and the Pi is unreachable from the LAN until a reboot, although the
# router still lists it as online. There the outage starts right after the hourly
# group key rekey, on 2.4 and 5 GHz alike. A reassociation heals it. The
# service below does that when the multicast counter stalls, sooner right
# after a rekey; the installed
# script explains the rules (internal/system/wifi_watchdog_test.go runs them).
if [ "$wifi_watchdog" = "1" ]; then
  case "$watchdog_stall_min" in
    '' | *[!0-9]*)
      warn "SMARTFINCH_WIFI_WATCHDOG_STALL_MIN=$watchdog_stall_min is not a number - using 5"
      watchdog_stall_min=5
      ;;
  esac
  [ "$watchdog_stall_min" -ge 3 ] || watchdog_stall_min=3
  case "$wifi_iface" in
    '' | *[!A-Za-z0-9_.-]*)
      warn "SMARTFINCH_WIFI_IFACE=$wifi_iface is not an interface name - using wlan0"
      wifi_iface=wlan0
      ;;
  esac
  if ! command -v iw >/dev/null 2>&1; then
    warn "iw not found - WLAN watchdog not installed"
  else
    cat > "$watchdog_bin" <<'WATCHDOG'
#!/bin/sh
# Managed by Smartfinch (deploy/tune-host.sh): WLAN watchdog.
#
# Once a minute it reads the interface's multicast RX counter. If the counter
# stalls for STALL_MIN minutes it reassociates. Right after a group key rekey
# (wpa_supplicant logs "Group rekeying completed") it waits only REKEY_CHECKS
# checks: on affected routers every rekey leaves the chip deaf, and waiting the
# full STALL_MIN cost 5 to 11 minutes per hour. A reassociation does not
# always heal the chip, so if the counter still stalls STALL_MIN minutes later
# it reloads the WLAN driver, and keeps doing so with doubling gaps (capped at
# an hour) until multicast flows again. Only then does it re-arm. A network
# without any multicast therefore costs one driver reload per hour at most.
# It starts armed because every deploy restarts it, and a restart can fall
# into an outage in which the counter never moves again. Disconnects and
# hotspot (AP) mode restart the count, except during an outage it is already
# healing: its own driver reloads disconnect too.
#
# Every action also lands in a small event file that the web UI shows under
# Settings > Device > Notices: testers see the watchdog fired without SSH or
# journalctl. Format per line: <epoch> <event> <iface> <minutes>.
iface="${SMARTFINCH_WIFI_IFACE:-wlan0}"
stall_min="${SMARTFINCH_WIFI_WATCHDOG_STALL_MIN:-5}"
events="${SMARTFINCH_WIFI_WATCHDOG_EVENTS:-/var/lib/smartfinch/wifi-watchdog.log}"
counter="/sys/class/net/$iface/statistics/multicast"
cursor=/run/smartfinch-wifi-watchdog.cursor
# Checks after a rekey without multicast before it reassociates. Two, not one:
# a quiet network may go a minute without multicast.
rekey_checks=2

# event <name> <message>: journal line plus event file, trimmed to 200 lines
# (the UI groups repeats, so four days of hourly outages stay readable).
# Events are rare (a few per day at most), so the SD card barely notices.
# A missing directory (web app not installed) only skips the file.
event() {
  echo "$2"
  {
    echo "$(date +%s) $1 $iface $idle" >> "$events" &&
      tail -n 200 "$events" > "$events.tmp" && mv "$events.tmp" "$events"
  } 2>/dev/null || true
}

# "Connected to <bssid>" only in station mode with a live association.
connected() { iw dev "$iface" link 2>/dev/null | grep -q '^Connected'; }

# rekeyed: wpa_supplicant finished a group key rekey on the interface since
# the last call. The cursor file makes journalctl return only new lines (a few
# ms). grep -c reads to the end: with -q, journalctl could die of SIGPIPE
# before it saves the cursor and report the same rekey again. Without
# journalctl or supplicant log lines it never fires; the stall rule still does.
rekeyed() {
  n=$(journalctl -q -t wpa_supplicant -o cat --cursor-file="$cursor" 2>/dev/null |
    grep -c "^$iface: WPA: Group rekeying completed")
  [ "${n:-0}" -gt 0 ]
}

reassociate() {
  [ "$(wpa_cli -i "$iface" reassociate 2>/dev/null)" = "OK" ] && return 0
  # wpa_cli needs the supplicant's control socket; NetworkManager is the fallback.
  uuid=$(nmcli -g GENERAL.CON-UUID device show "$iface" 2>/dev/null)
  [ -n "$uuid" ] && nmcli connection up uuid "$uuid" >/dev/null 2>&1
}

# reset_link: the next step when a reassociation left the chip deaf. It
# renews the group key, but the stuck state can survive it; reloading the
# driver restarts the chip's firmware. Modules that hold the driver (e.g.
# brcmfmac_wcc) go out and back in with it. Without a loadable driver the
# interface goes down and up instead. NetworkManager reconnects on its own;
# the nudge covers a connection without autoconnect.
reset_link() {
  uuid=$(nmcli -g GENERAL.CON-UUID device show "$iface" 2>/dev/null)
  driver=$(readlink "/sys/class/net/$iface/device/driver/module" 2>/dev/null)
  driver=${driver##*/}
  case $driver in *[!A-Za-z0-9_-]*) driver="" ;; esac
  holders=""
  [ -n "$driver" ] && holders=$(ls "/sys/module/$driver/holders" 2>/dev/null)
  # shellcheck disable=SC2086 # holders is a list of module names
  if [ -n "$driver" ] && modprobe -r $holders "$driver" 2>/dev/null; then
    sleep 5
    modprobe "$driver" || return 1
    for h in $holders; do modprobe "$h" 2>/dev/null; done
  else
    ip link set dev "$iface" down && sleep 2 && ip link set dev "$iface" up || return 1
  fi
  if [ -n "$uuid" ]; then
    sleep 10
    nmcli connection up uuid "$uuid" >/dev/null 2>&1
  fi
  return 0
}

echo "watching $iface: reassociate after $stall_min min without multicast, $rekey_checks min after a group rekey"
# Start at the end of the journal: rekeys from before the start are history.
rm -f "$cursor"
journalctl -q -t wpa_supplicant -n 0 --cursor-file="$cursor" >/dev/null 2>&1 || true
last=""
idle=0
# Checks without multicast since a group rekey; empty: no rekey pending.
after_rekey=""
armed=1
# healing: 0 no outage, 1 reassociated, 2 driver reloaded, 3 still_stalled
# reported (once per outage; later reloads only log "reset").
healing=0
since=0
gap=0
max_gap=60
# idle and since count checks, not seconds: each one takes at least a minute,
# so they never run ahead of real time, and clock jumps from the time sync
# don't matter.
while sleep 60; do
  if ! connected || ! count=$(cat "$counter" 2>/dev/null); then
    # A new association brings a fresh group key: a pending rekey is moot.
    last=""
    after_rekey=""
    continue
  fi
  # The rekey may come after the multicast this check counted (seen: a
  # reassociation lands on the other band half a minute before its rekey),
  # so a rekey always starts the count, and only later multicast clears it.
  rekey=0
  rekeyed && rekey=1
  if [ "$count" != "$last" ]; then
    if [ -n "$last" ]; then
      [ "$healing" -ne 0 ] && event resumed "multicast reception on $iface resumed"
      armed=1
      healing=0
      idle=0
      after_rekey=""
    elif [ "$healing" -eq 0 ]; then
      idle=0
    fi
    # After a reconnect during healing the outage goes on: a reloaded driver
    # starts its counter over, so the first value proves nothing.
    last=$count
    [ "$rekey" -eq 1 ] && after_rekey=0
    continue
  fi
  idle=$((idle + 1))
  since=$((since + 1))
  if [ "$rekey" -eq 1 ]; then
    after_rekey=0
  elif [ -n "$after_rekey" ]; then
    after_rekey=$((after_rekey + 1))
  fi
  stalled=0
  [ "$idle" -ge "$stall_min" ] && stalled=1
  [ -n "$after_rekey" ] && [ "$after_rekey" -ge "$rekey_checks" ] && stalled=1
  if [ "$armed" -eq 1 ] && [ "$stalled" -eq 1 ]; then
    if [ "$idle" -ge "$stall_min" ]; then
      event reassociate "no multicast on $iface for $idle min - reassociating"
    else
      event rekey_reassociate "no multicast on $iface for $idle min after a group rekey - reassociating"
    fi
    reassociate || event reassociate_failed "reassociating $iface failed"
    armed=0
    after_rekey=""
    healing=1
    since=0
    gap=$stall_min
  elif [ "$healing" -ne 0 ] && [ "$since" -ge "$gap" ]; then
    if [ "$healing" -eq 2 ]; then
      event still_stalled "still no multicast on $iface after reloading the WLAN driver - retrying, at least hourly"
      healing=3
    fi
    event reset "no multicast on $iface for $idle min - reloading the WLAN driver"
    reset_link || event reset_failed "reloading the WLAN driver for $iface failed"
    [ "$healing" -eq 1 ] && healing=2
    since=0
    gap=$((gap * 2))
    if [ "$gap" -gt "$max_gap" ]; then gap=$max_gap; fi
  fi
done
WATCHDOG
    chmod 0755 "$watchdog_bin"
    # No PrivateTmp: wpa_cli binds its reply socket in /tmp, and the
    # supplicant outside a private /tmp could not answer it.
    cat > "$watchdog_unit" <<EOF
# Managed by Smartfinch (deploy/tune-host.sh).
[Unit]
Description=Smartfinch WLAN watchdog (reconnects, then reloads the driver, when multicast reception stalls)
After=NetworkManager.service

[Service]
Type=simple
Environment=SMARTFINCH_WIFI_IFACE=$wifi_iface
Environment=SMARTFINCH_WIFI_WATCHDOG_STALL_MIN=$watchdog_stall_min
ExecStart=$watchdog_bin
Restart=always
RestartSec=30
Nice=10
NoNewPrivileges=true
ProtectSystem=full
ProtectHome=true

[Install]
WantedBy=multi-user.target
EOF
    systemctl daemon-reload
    systemctl enable "$watchdog_service" >/dev/null 2>&1 || true
    systemctl restart "$watchdog_service" || true
    if systemctl is-active --quiet "$watchdog_service"; then
      echo "WLAN watchdog: active on $wifi_iface (reassociates after $watchdog_stall_min min without multicast, 2 min after a group rekey)"
    else
      warn "WLAN watchdog is not running - see journalctl -u $watchdog_service"
    fi
  fi
elif [ -f "$watchdog_unit" ]; then
  systemctl disable --now "$watchdog_service" >/dev/null 2>&1 || true
  rm -f "$watchdog_unit" "$watchdog_bin"
  systemctl daemon-reload
  echo "WLAN watchdog: removed (SMARTFINCH_WIFI_WATCHDOG=0)"
fi
