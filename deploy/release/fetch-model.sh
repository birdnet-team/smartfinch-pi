#!/usr/bin/env sh
# Downloads the BirdNET v2.4 TFLite model (fp16) from its official Zenodo
# record and keeps the files the Pi needs: audio model, range model (F-32)
# and the German and English species names (F-31). The model is not in git;
# release builds (deploy/release/package.sh) and developers fetch it here.
#
# Every kept file is checked against birdnet-model.sha256 next to this
# script, so a changed upstream file fails the build instead of shipping.
#
# Usage: sh deploy/release/fetch-model.sh <model-dir>
#   e.g. sh deploy/release/fetch-model.sh data/BirdNET_v2.4_tflite_fp16
set -eu

url="https://zenodo.org/records/15050749/files/BirdNET_v2.4_tflite_fp16.zip?download=1"
out="${1:?usage: fetch-model.sh <model-dir>}"
pins="$(cd "$(dirname "$0")" && pwd)/birdnet-model.sha256"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Downloading BirdNET model from Zenodo (about 53 MB)..."
curl -fsSL --retry 3 -o "$tmp/model.zip" "$url"
# shellcheck disable=SC2046 # one argument per pinned file
unzip -q -o "$tmp/model.zip" $(awk '{print $2}' "$pins") -d "$tmp/model"
(cd "$tmp/model" && sha256sum -c --quiet "$pins")

mkdir -p "$out"
cp -R "$tmp/model"/. "$out"/
echo "Model files in $out:"
(cd "$out" && sha256sum -c "$pins")
