#!/usr/bin/env sh
# Builds the release files of one version (F-71) into <out-dir>:
#
#   install.sh                  installer, pinned to this version and repo
#   smartfinch-linux-arm64      app binary, 64-bit Raspberry Pi OS
#   smartfinch-linux-armv7      app binary, 32-bit Raspberry Pi OS
#   smartfinch-deploy.tar.gz    install scripts, systemd units, sidecar
#   birdnet-model-v2.4.tar.gz   BirdNET model and labels with attribution
#   SHA256SUMS                  checksums of all of the above
#
# The release workflow adds the SD image and recomputes SHA256SUMS.
#
# Usage: sh deploy/release/package.sh <version> <model-dir> <out-dir>
#   <model-dir> as written by fetch-model.sh; checked against its pins.
# Environment: SMARTFINCH_REPO=owner/name (default birdnet-team/smartfinch-pi),
#   the GitHub repository install.sh and the update from the UI (F-39,
#   main.releaseRepo) download from.
set -eu

version="${1:?usage: package.sh <version> <model-dir> <out-dir>}"
model="${2:?usage: package.sh <version> <model-dir> <out-dir>}"
out="${3:?usage: package.sh <version> <model-dir> <out-dir>}"
repo="${SMARTFINCH_REPO:-birdnet-team/smartfinch-pi}"

# Both end up in a URL and a sed replacement inside install.sh.
case "$version" in
  "" | *[!A-Za-z0-9._+-]*) echo "invalid version: $version" >&2; exit 1 ;;
esac
case "$repo" in
  /* | */ | */*/* | *[!A-Za-z0-9._/-]*) echo "invalid SMARTFINCH_REPO: $repo" >&2; exit 1 ;;
  */*) ;;
  *) echo "invalid SMARTFINCH_REPO: $repo" >&2; exit 1 ;;
esac

release_dir="$(cd "$(dirname "$0")" && pwd)"
deploy_dir="$(dirname "$release_dir")"
root="$(dirname "$deploy_dir")"
model="$(cd "$model" && pwd)"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

# Same archive bytes for the same commit: fixed owner, order and file times.
mtime="${SOURCE_DATE_EPOCH:-$(git -C "$root" log -1 --format=%ct 2>/dev/null || date +%s)}"
pack() { # pack <archive> <dir>
  tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$mtime" \
    -C "$2" -czf "$1" .
}

echo "==> Binaries ($version)"
for target in arm64 armv7; do
  case "$target" in
    arm64) goarch=arm64 goarm="" ;;
    armv7) goarch=arm goarm=7 ;;
  esac
  (cd "$root" && CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" GOARM="$goarm" \
    go build -trimpath -ldflags="-s -w -X main.version=$version -X main.releaseRepo=$repo" \
    -o "$out/smartfinch-linux-$target" .)
done

# Layout as in deploy/, so the scripts find each other by relative path.
echo "==> smartfinch-deploy.tar.gz"
mkdir -p "$stage/deploy/systemd" "$stage/deploy/birdnet" "$stage/deploy/avahi" "$stage/deploy/networkmanager"
cp "$deploy_dir/install-smartfinch.sh" "$deploy_dir/tune-host.sh" "$stage/deploy/"
cp "$deploy_dir/systemd/smartfinch.service" "$deploy_dir/systemd/smartfinch-update.service" \
  "$deploy_dir/systemd/smartfinch-reset.service" "$stage/deploy/systemd/"
cp "$deploy_dir/avahi/smartfinch-http.service" "$stage/deploy/avahi/"
cp "$deploy_dir/networkmanager/smartfinch-captive.conf" "$stage/deploy/networkmanager/"
cp "$deploy_dir/birdnet/install-birdnet.sh" "$deploy_dir/birdnet/birdnet_server.py" \
  "$deploy_dir/birdnet/birdnet-server.service" "$stage/deploy/birdnet/"
cp "$root/LICENSE" "$root/NOTICE" "$stage/deploy/"
echo "$version" > "$stage/deploy/VERSION"
pack "$out/smartfinch-deploy.tar.gz" "$stage/deploy"

echo "==> birdnet-model-v2.4.tar.gz"
(cd "$model" && sha256sum -c --quiet "$release_dir/birdnet-model.sha256")
mkdir -p "$stage/model"
# shellcheck disable=SC2046 # one argument per pinned file
(cd "$model" && cp --parents $(awk '{print $2}' "$release_dir/birdnet-model.sha256") "$stage/model/")
# CC BY-NC-SA: the attribution travels with the model (NOTICE, section BirdNET).
cp "$root/NOTICE" "$stage/model/NOTICE"
pack "$out/birdnet-model-v2.4.tar.gz" "$stage/model"

echo "==> install.sh"
sed -e "s|__SMARTFINCH_VERSION__|$version|" -e "s|__SMARTFINCH_REPO__|$repo|" \
  "$deploy_dir/install.sh" > "$out/install.sh"

echo "==> SHA256SUMS"
(cd "$out" && rm -f SHA256SUMS && sha256sum -- * > SHA256SUMS && cat SHA256SUMS)
