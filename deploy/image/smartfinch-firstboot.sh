#!/bin/sh
# First boot of the Smartfinch SD image (F-71), run once by
# smartfinch-firstboot.service, which then disables itself. Does what needs
# the running device and therefore cannot be baked into the image.
set -u

# Raspberry Pi OS starts every radio blocked (rfkill default_state=0) until a
# WLAN country is set. The image sets the country on the kernel command line
# and NetworkManager's WLAN switch; this lifts the block, as raspi-config does
# when a country is chosen, so the hotspot with the setup wizard (F-02) can
# come up. systemd-rfkill saves the state for every later boot.
wlan_on() {
  # The WLAN chip can show up seconds after boot (SDIO probe on the Zero 2 W).
  waited=0
  while [ "$waited" -lt 60 ]; do
    for type in /sys/class/rfkill/rfkill*/type; do
      if [ "$(cat "$type" 2>/dev/null)" = "wlan" ]; then
        break 2
      fi
    done
    sleep 1
    waited=$((waited + 1))
  done
  if [ "$waited" -ge 60 ]; then
    echo "WARN: no WLAN device after 60 s - switching WLAN on anyway" >&2
  fi
  # NetworkManager lifts the rfkill block itself; rfkill covers the case
  # where it does not.
  nmcli radio wifi on || echo "WARN: nmcli radio wifi on failed" >&2
  if command -v rfkill >/dev/null 2>&1; then
    rfkill unblock wifi || echo "WARN: rfkill unblock wifi failed" >&2
  fi
  echo "WLAN on: $(nmcli radio wifi 2>/dev/null || echo unknown)"
}

wlan_on

# Swap on low memory, WLAN power saving off, WLAN watchdog: they depend on the
# board (RAM) and need the running system.
sh /opt/smartfinch/tune-host.sh || echo "WARN: host tuning failed - see messages above" >&2
exit 0
