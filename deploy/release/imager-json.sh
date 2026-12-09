#!/usr/bin/env sh
# Writes the Raspberry Pi Imager repository file (F-71) for one SD image:
# an os_list with a single "Smartfinch Pi" entry that points at the image of
# this release. Loaded in Imager 2 (App Options -> Content Repository, or
# rpi-imager --repo), it lists Smartfinch and offers OS customisation
# (hostname, user, SSH, Wi-Fi, locale). Imager offers no customisation for an
# image chosen with "Use custom", because only a repository entry can declare
# init_format.
#
# init_format "cloudinit-rpi" is what Raspberry Pi's own list declares for
# Raspberry Pi OS Lite (Trixie), the base of the image; build-image.sh keeps
# its cloud-init setup untouched. The Pi Zero 2 W uses the pi3-64bit tag.
#
# Usage: sh deploy/release/imager-json.sh <version> <image.img.xz> <out.json>
#   <image.img.xz> as published in the release of <version>
# Environment: SMARTFINCH_REPO=owner/name (default birdnet-team/smartfinch-pi),
#   the GitHub repository whose release serves the image.
set -eu

version="${1:?usage: imager-json.sh <version> <image.img.xz> <out.json>}"
image="${2:?usage: imager-json.sh <version> <image.img.xz> <out.json>}"
out="${3:?usage: imager-json.sh <version> <image.img.xz> <out.json>}"
repo="${SMARTFINCH_REPO:-birdnet-team/smartfinch-pi}"
name="$(basename "$image")"

# All three end up unescaped in JSON strings and a URL.
case "$version" in
  "" | *[!A-Za-z0-9._+-]*) echo "invalid version: $version" >&2; exit 1 ;;
esac
case "$repo" in
  /* | */ | */*/* | *[!A-Za-z0-9._/-]*) echo "invalid SMARTFINCH_REPO: $repo" >&2; exit 1 ;;
  */*) ;;
  *) echo "invalid SMARTFINCH_REPO: $repo" >&2; exit 1 ;;
esac
case "$name" in
  *[!A-Za-z0-9._+-]*) echo "invalid image file name: $name" >&2; exit 1 ;;
  *.img.xz) ;;
  *) echo "not an .img.xz file: $name" >&2; exit 1 ;;
esac
[ -f "$image" ] || { echo "image not found: $image" >&2; exit 1; }

# Imager checks the download against image_download_sha256 and the written
# card against extract_sha256; extract_size sizes the progress bar.
download_size=$(wc -c < "$image" | tr -d ' ')
download_sha256=$(sha256sum < "$image" | cut -d' ' -f1)
extract_size=$(xz --robot --list "$image" | awk '$1 == "totals" { print $5 }')
extract_sha256=$(xz -dc "$image" | sha256sum | cut -d' ' -f1)
case "$extract_size" in
  '' | *[!0-9]*) echo "cannot read the unpacked size of $image" >&2; exit 1 ;;
esac

cat > "$out" <<EOF
{
  "os_list": [
    {
      "name": "Smartfinch Pi $version",
      "description": "Offline BirdNET bird detector. Raspberry Pi OS Lite (64-bit) with Smartfinch installed; opens a Wi-Fi hotspot with the setup wizard at first start.",
      "url": "https://github.com/$repo/releases/download/$version/$name",
      "website": "https://github.com/$repo",
      "init_format": "cloudinit-rpi",
      "devices": ["pi5-64bit", "pi4-64bit", "pi3-64bit"],
      "release_date": "$(date -u +%Y-%m-%d)",
      "image_download_size": $download_size,
      "image_download_sha256": "$download_sha256",
      "extract_size": $extract_size,
      "extract_sha256": "$extract_sha256"
    }
  ]
}
EOF
echo "==> $out ($name, $extract_size bytes unpacked)"
