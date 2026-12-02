#!/usr/bin/env sh
# Installs the BirdNET TFLite sidecar on the Raspberry Pi.
#
# Expects the BirdNET v2.4 tflite model to be available; copy it from the
# repository first (see documentation/deployment.md):
#   scp -r data/BirdNET_v2.4_tflite_fp16 admin@raspberrypi.local:/tmp/birdnet-model
#   scp deploy/birdnet/birdnet_server.py deploy/birdnet/birdnet-server.service \
#       deploy/birdnet/install-birdnet.sh admin@raspberrypi.local:/tmp/
#   ssh admin@raspberrypi.local 'sudo sh /tmp/install-birdnet.sh /tmp/birdnet-model'
# install.sh (F-71) calls it with the model from the release.
#
# Environment:
#   SMARTFINCH_TUNE_HOST=0     skip tune-host.sh (the caller runs it)
#   SMARTFINCH_IMAGE_BUILD=1   SD image build: enable the service, start nothing
set -eu

if [ "$(id -u)" -ne 0 ]; then
  echo "Run as root: sudo $0 /path/to/model-dir" >&2
  exit 1
fi

# No TFLite runtime for 32-bit with Python 3.12 or newer (Trixie): see the
# pip step below. Fail before anything is installed, with a clear reason.
if [ "$(dpkg --print-architecture 2>/dev/null || true)" = "armhf" ] &&
  python3 -c 'import sys; sys.exit(sys.version_info < (3, 12))' 2>/dev/null; then
  echo "32-bit Raspberry Pi OS with $(python3 -V 2>&1) is not supported: the BirdNET runtime has no 32-bit build for Python 3.12 or newer (Trixie). Use 64-bit Raspberry Pi OS, or 32-bit Bookworm." >&2
  exit 1
fi

model_src="${1:-/tmp/birdnet-model}"
if [ ! -f "$model_src/audio-model-fp16.tflite" ]; then
  echo "Model not found: $model_src/audio-model-fp16.tflite" >&2
  exit 1
fi
# The range model powers the species filter by location and season (F-32).
# Optional: without it the sidecar runs, and the app stores all species.
if [ ! -f "$model_src/meta-model.tflite" ]; then
  echo "Note: $model_src/meta-model.tflite missing - species filter by location will be unavailable." >&2
fi

script_dir="$(dirname "$0")"
image_build="${SMARTFINCH_IMAGE_BUILD:-0}"

# Swap must be active before pip install: on a Pi Zero 2 W (512 MB) numpy and
# the TFLite runtime can otherwise run out of memory. tune-host.sh lies next to
# this script when staged by install-birdnet-pi.ps1, one level up in the repo
# and the release bundle. An image build installs on the build host instead.
if [ "$image_build" != "1" ] && [ "${SMARTFINCH_TUNE_HOST:-1}" != "0" ]; then
  for tune in "$script_dir/tune-host.sh" "$script_dir/../tune-host.sh"; do
    if [ -f "$tune" ]; then
      sh "$tune" || echo "WARN: host tuning failed - see messages above" >&2
      break
    fi
  done
fi

base=/opt/smartfinch/birdnet
install -d -m 0755 "$base" "$base/model"

# Python virtualenv with a TFLite interpreter + numpy (prebuilt aarch64 wheels).
if [ ! -x "$base/venv/bin/python3" ]; then
  if ! python3 -m venv "$base/venv"; then
    rm -rf "$base/venv"
    apt-get update && apt-get install -y python3-venv
    python3 -m venv "$base/venv"
  fi
fi
"$base/venv/bin/pip" install --upgrade pip >/dev/null
# tflite-runtime ships wheels only up to Python 3.11 (Raspberry Pi OS
# Bookworm), for aarch64 and armv7l. Newer OS releases (Trixie: Python 3.13)
# need its successor ai-edge-litert, which is aarch64 only (checked above).
# The numpy<2 pin only matters for tflite-runtime, which was built against
# numpy 1.x.
if "$base/venv/bin/python3" -c 'import sys; sys.exit(sys.version_info < (3, 12))'; then
  "$base/venv/bin/pip" install numpy "ai-edge-litert==2.2.0"
else
  "$base/venv/bin/pip" install "numpy<2" tflite-runtime
fi

cp -r "$model_src"/. "$base/model/"
# Uploads from Windows can arrive as 0700; keep the model world-readable.
chmod -R u=rwX,go=rX "$base/model"
install -m 0755 "$script_dir/birdnet_server.py" "$base/birdnet_server.py"
install -m 0644 "$script_dir/birdnet-server.service" /etc/systemd/system/birdnet-server.service

systemctl daemon-reload
systemctl enable birdnet-server.service
if [ "$image_build" = "1" ]; then
  exit 0
fi
systemctl restart birdnet-server.service

echo "Waiting for sidecar health..."
for i in $(seq 1 30); do
  if curl -sf http://127.0.0.1:7667/healthz >/dev/null 2>&1; then
    echo "BirdNET sidecar is up:"
    curl -s http://127.0.0.1:7667/healthz
    echo
    exit 0
  fi
  sleep 2
done
echo "Sidecar did not become healthy; check: journalctl -u birdnet-server -n 50" >&2
exit 1
