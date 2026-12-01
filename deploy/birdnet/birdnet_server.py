#!/usr/bin/env python3
"""BirdNET TFLite analysis sidecar for Smartfinch Pi.

Loads the BirdNET v2.4 TFLite audio model once and serves analysis requests
over local HTTP, so the Go application never pays the model-load cost per
audio chunk (essential on a Raspberry Pi Zero 2 W).

API:
    GET  /healthz      -> {"ok": true, "model": "...", "labels": 6522,
                           "rangeModel": true, "highpassHz": 100.0}
    POST /analyze      <- {"path": "/abs/file.wav", "minConfidence": 0.75}
                       -> {"detections": [{"commonName": "...",
                                           "scientificName": "...",
                                           "confidence": 0.91,
                                           "startSec": 0.0, "endSec": 3.0}]}
    POST /spectrogram  <- {"path": "/abs/file.wav", "startSec": 0, "endSec": 3}
                       -> image/png (mel-ish STFT spectrogram)
    POST /species      <- {"latitude": 52.52, "longitude": 13.4, "week": 20,
                           "threshold": 0.03}
                       -> {"week": 20, "threshold": 0.03,
                           "species": [{"scientificName": "...",
                                        "commonName": "...", "score": 0.97}]}
                       Species the BirdNET range model ("meta model") expects
                       at the place and week (1-48, four per month; -1 =
                       whole year), most likely first. 503 without the model.

Dependencies: numpy, tflite-runtime (Python <= 3.11) or ai-edge-litert
(Python >= 3.12), see install-birdnet.sh. The spectrogram PNG is encoded with
numpy + zlib only (no matplotlib/Pillow).
"""

import argparse
import json
import os
import struct
import sys
import threading
import time
import wave
import zlib
from collections import OrderedDict
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import numpy as np

try:
    from tflite_runtime.interpreter import Interpreter
except ImportError:
    try:  # successor of tflite-runtime; the only option on Python >= 3.12
        from ai_edge_litert.interpreter import Interpreter  # type: ignore
    except ImportError:  # fall back to full TensorFlow if present
        from tensorflow.lite import Interpreter  # type: ignore

SAMPLE_RATE = 48000
WINDOW_SECONDS = 3  # BirdNET v2.4: fixed 3 second analysis windows
WINDOW = WINDOW_SECONDS * SAMPLE_RATE  # raw waveform input length
MIN_WINDOW = WINDOW // 2  # shorter trailing windows are dropped

# Rumble, wind, handling noise and mains hum lie below ~100 Hz and are often
# the loudest part of a quiet recording (90 %+ of the energy on the station's
# microphone). BirdNET scales every window to full range before analysis, so
# this energy alone made it report crakes, pigeons and owls at 70-99 % in
# near-silence. Practically no bird calls that low, so each window is
# high-passed first. Override with --highpass (0 = off).
DEFAULT_HIGHPASS_HZ = 100.0
HIGHPASS_ORDER = 4  # Butterworth magnitude response, 24 dB per octave


def log(msg):
    print(f"birdnet-server: {msg}", flush=True)


def sigmoid(x):
    return 1.0 / (1.0 + np.exp(-np.clip(x, -15, 15)))


def load_labels(path):
    labels = []
    with open(path, encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if line:
                labels.append(line)
    if not labels:
        raise ValueError(f"no labels found in {path}")
    return labels


def split_label(label):
    sci, _, common = label.partition("_")
    return (common.strip() or sci.strip()), sci.strip()


def read_wav_mono_48k(path):
    """Read a PCM16 wav file as float32 mono in [-1, 1] at 48 kHz."""
    with wave.open(path, "rb") as wf:
        channels = wf.getnchannels()
        width = wf.getsampwidth()
        rate = wf.getframerate()
        frames = wf.readframes(wf.getnframes())
    if width != 2:
        raise ValueError(f"unsupported sample width {width * 8} bit (want 16 bit PCM)")
    data = np.frombuffer(frames, dtype=np.int16).astype(np.float32) / 32768.0
    if channels > 1:
        data = data[: len(data) // channels * channels]
        data = data.reshape(-1, channels).mean(axis=1)
    if rate != SAMPLE_RATE:
        n_out = int(round(len(data) * SAMPLE_RATE / rate))
        data = np.interp(
            np.linspace(0.0, len(data) - 1, n_out, dtype=np.float64),
            np.arange(len(data), dtype=np.float64),
            data,
        ).astype(np.float32)
    return data


def highpass(audio, cutoff_hz, order=HIGHPASS_ORDER):
    """Zero-phase high-pass with a Butterworth magnitude response, applied in
    the frequency domain. Reflect padding keeps the edges free of the step a
    circular FFT filter would otherwise turn into a click."""
    if cutoff_hz <= 0 or len(audio) < 2:
        return audio
    pad = min(len(audio) - 1, SAMPLE_RATE // 10)
    padded = np.pad(audio - np.mean(audio), pad, mode="reflect")
    spectrum = np.fft.rfft(padded)
    ratio = (np.fft.rfftfreq(len(padded), 1.0 / SAMPLE_RATE) / cutoff_hz) ** order
    spectrum *= ratio / np.sqrt(1.0 + ratio * ratio)
    return np.fft.irfft(spectrum, len(padded))[pad : pad + len(audio)].astype(np.float32)


class Analyzer:
    def __init__(self, model_path, labels_path, threads, highpass_hz=DEFAULT_HIGHPASS_HZ):
        self.highpass_hz = max(0.0, float(highpass_hz))
        self.labels = load_labels(labels_path)
        self.interpreter = Interpreter(model_path=model_path, num_threads=threads)
        self.interpreter.allocate_tensors()
        self.input_index = self.interpreter.get_input_details()[0]["index"]
        in_shape = self.interpreter.get_input_details()[0]["shape"]
        out_shape = self.interpreter.get_output_details()[0]["shape"]
        self.output_index = self.interpreter.get_output_details()[0]["index"]
        self.lock = threading.Lock()
        if int(np.prod(in_shape)) != WINDOW:
            raise ValueError(
                f"model input shape {in_shape} does not match {WINDOW} raw samples; "
                "this server requires the BirdNET v2.4 raw-audio tflite model"
            )
        if int(np.prod(out_shape)) != len(self.labels):
            log(
                f"warning: model outputs {int(np.prod(out_shape))} classes but "
                f"{len(self.labels)} labels are loaded"
            )
        self.model_name = model_path

    def analyze(self, path, min_conf, overlap=0.0):
        audio = read_wav_mono_48k(path)
        if len(audio) < MIN_WINDOW:
            raise ValueError(f"audio too short for analysis: {len(audio)} samples")
        # BirdNET runs on fixed 3s windows. The step between window starts is
        # 3s - overlap (overlap in [0, 2.5]); smaller step = more overlap = more
        # inference calls. endSec is always start + 3s (the window length).
        overlap = max(0.0, min(2.5, float(overlap)))
        step = max(1, int(round((WINDOW_SECONDS - overlap) * SAMPLE_RATE)))
        detections = []
        started = time.monotonic()
        windows = 0
        with self.lock:
            for start in range(0, len(audio), step):
                chunk = audio[start : start + WINDOW]
                if len(chunk) < MIN_WINDOW:
                    break
                # Per window, not per file: memory stays flat for 60 s captures.
                chunk = highpass(chunk, self.highpass_hz)
                if len(chunk) < WINDOW:
                    chunk = np.pad(chunk, (0, WINDOW - len(chunk)))
                self.interpreter.set_tensor(
                    self.input_index, chunk.reshape(1, WINDOW).astype(np.float32)
                )
                self.interpreter.invoke()
                logits = self.interpreter.get_tensor(self.output_index).flatten()
                confs = sigmoid(logits)
                windows += 1
                for idx in np.flatnonzero(confs >= min_conf):
                    common, sci = split_label(self.labels[idx]) if idx < len(self.labels) else (f"species_{idx}", "")
                    detections.append(
                        {
                            "commonName": common,
                            "scientificName": sci,
                            "confidence": round(float(confs[idx]), 4),
                            "startSec": round(start / SAMPLE_RATE, 3),
                            "endSec": round(start / SAMPLE_RATE + WINDOW_SECONDS, 3),
                        }
                    )
        detections.sort(key=lambda d: d["confidence"], reverse=True)
        log(
            f"analyzed {path}: {windows} windows (overlap {overlap}s) in "
            f"{time.monotonic() - started:.1f}s, {len(detections)} detections >= {min_conf}"
        )
        return detections


class RangeModel:
    """BirdNET range model ("meta model"): from latitude, longitude and week
    of the year it estimates for every label how likely the species occurs
    there (sigmoid output, same label order as the audio model).

    The app asks rarely: about once a week for the filter, and once per week
    of stored detections after a start or a settings change (display
    filter, up to 48 queries in a row). So the interpreter is loaded on
    demand and released after IDLE_SECONDS without a query, instead of
    holding it in the 512 MB of a Pi Zero 2 W next to the audio model. Raw
    scores are cached per place and week; trying other thresholds then
    costs no inference.
    """

    CACHE_SIZE = 8
    IDLE_SECONDS = 60

    def __init__(self, model_path, labels):
        self.model_path = model_path
        self.labels = labels
        self.lock = threading.Lock()
        self.cache = OrderedDict()
        self._interpreter = None
        self._last_used = 0.0
        self._release_timer = None

    def available(self):
        return bool(self.model_path) and os.path.isfile(self.model_path)

    def _loaded_interpreter(self):
        """The interpreter, loaded if needed; the idle timer restarts.
        Callers hold self.lock."""
        if self._interpreter is None:
            interpreter = Interpreter(model_path=self.model_path, num_threads=1)
            interpreter.allocate_tensors()
            if int(np.prod(interpreter.get_input_details()[0]["shape"])) != 3:
                raise ValueError(
                    f"range model input shape {interpreter.get_input_details()[0]['shape']} "
                    "is not [1, 3] (lat, lon, week)"
                )
            self._interpreter = interpreter
        self._last_used = time.monotonic()
        if self._release_timer is not None:
            self._release_timer.cancel()
        self._release_timer = threading.Timer(self.IDLE_SECONDS, self._release_if_idle)
        self._release_timer.daemon = True
        self._release_timer.start()
        return self._interpreter

    def _release_if_idle(self):
        with self.lock:
            if time.monotonic() - self._last_used >= self.IDLE_SECONDS - 1:
                self._interpreter = None
                self._release_timer = None

    def scores(self, lat, lon, week):
        key = (round(lat, 4), round(lon, 4), int(week))
        with self.lock:
            if key in self.cache:
                self.cache.move_to_end(key)
                return self.cache[key]
            started = time.monotonic()
            interpreter = self._loaded_interpreter()
            inp = interpreter.get_input_details()[0]
            out = interpreter.get_output_details()[0]
            interpreter.set_tensor(
                inp["index"], np.array([[lat, lon, week]], dtype=np.float32)
            )
            interpreter.invoke()
            scores = np.array(interpreter.get_tensor(out["index"]), dtype=np.float32).flatten()
            if len(scores) != len(self.labels):
                log(
                    f"warning: range model outputs {len(scores)} classes but "
                    f"{len(self.labels)} labels are loaded"
                )
            self.cache[key] = scores
            while len(self.cache) > self.CACHE_SIZE:
                self.cache.popitem(last=False)
            log(
                f"range model: lat {lat} lon {lon} week {week} in "
                f"{time.monotonic() - started:.1f}s"
            )
            return scores

    def species(self, lat, lon, week, threshold):
        scores = self.scores(lat, lon, week)
        species = []
        for idx in np.flatnonzero(scores >= threshold):
            if idx >= len(self.labels):
                continue
            common, sci = split_label(self.labels[idx])
            species.append(
                {
                    "scientificName": sci,
                    "commonName": common,
                    "score": round(float(scores[idx]), 4),
                }
            )
        species.sort(key=lambda s: s["score"], reverse=True)
        return species


def parse_species_request(req):
    """Validate a /species request; raises ValueError with a readable message."""
    lat = float(req["latitude"])
    lon = float(req["longitude"])
    week = int(req.get("week", -1))
    threshold = float(req.get("threshold", 0.03))
    if not (-90.0 <= lat <= 90.0 and -180.0 <= lon <= 180.0):
        raise ValueError("latitude must be in [-90, 90], longitude in [-180, 180]")
    if week != -1 and not 1 <= week <= 48:
        raise ValueError("week must be 1-48 (four per month) or -1 for the whole year")
    if not 0.0 < threshold < 1.0:
        raise ValueError("threshold must be between 0 and 1")
    return lat, lon, week, threshold


# --- Spectrogram rendering (numpy + zlib only) ---------------------------

# Colormap "Farn & Sonne" in the colours of the web UI (F-81 "Moos Farn"):
# near-black -> moss -> fern green -> sunflower -> pale cream. Control points
# (value, R, G, B), linearly interpolated. The first colour is the frame
# around the image (--color-spectrogram-bg in color-component-aliases.css).
_CMAP = np.array(
    [
        [0.0, 18, 16, 13],
        [0.25, 26, 45, 23],
        [0.5, 82, 126, 74],
        [0.75, 224, 184, 92],
        [1.0, 252, 239, 196],
    ],
    dtype=np.float64,
)


def _apply_colormap(norm):
    """Map a 2D array in [0,1] to an HxWx3 uint8 RGB image via _CMAP."""
    xs = _CMAP[:, 0]
    flat = norm.reshape(-1)
    rgb = np.empty((flat.size, 3), dtype=np.float64)
    for c in range(3):
        rgb[:, c] = np.interp(flat, xs, _CMAP[:, c + 1])
    return rgb.reshape(norm.shape + (3,)).clip(0, 255).astype(np.uint8)


def _write_png(rgb):
    """Encode an HxWx3 uint8 array as a PNG (truecolor, 8-bit)."""
    height, width, _ = rgb.shape
    # Each scanline is prefixed with a filter-type byte (0 = none).
    raw = np.zeros((height, width * 3 + 1), dtype=np.uint8)
    raw[:, 1:] = rgb.reshape(height, width * 3)
    compressed = zlib.compress(raw.tobytes(), 6)

    def chunk(tag, data):
        out = struct.pack(">I", len(data)) + tag + data
        crc = zlib.crc32(tag + data) & 0xFFFFFFFF
        return out + struct.pack(">I", crc)

    sig = b"\x89PNG\r\n\x1a\n"
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
    return sig + chunk(b"IHDR", ihdr) + chunk(b"IDAT", compressed) + chunk(b"IEND", b"")


# Cap the audio fed to the spectrogram so a long capture cannot spike CPU/RAM
# on the Pi Zero 2 W. A few seconds is plenty to visualize a bird call.
SPECTROGRAM_MAX_SECONDS = 12

# Lowest frequency shown. The DC bin and sub-~250 Hz bins carry no bird-song
# information: the Hann window leaks energy into the DC bin and these few bins
# are the loudest in a typical recording (rumble/handling), so under
# max-normalization they rendered as a bright band along the bottom edge that
# did not match the rest of the image. Displaying from SPECTROGRAM_MIN_HZ
# upward removes that artifact without changing the top of the band.
SPECTROGRAM_MIN_HZ = 250

# Contrast of the image. Scaling log1p(magnitude) by the loudest pixel left
# quiet clips almost black: the magnitudes of a quiet clip are far below 1,
# where log1p is nearly linear, and a single click or gust set the maximum.
# The image now spans from the clip's noise floor to its loud tail (a high
# percentile, so one transient cannot set the scale), in dB. The floor sits a
# little above the median so more of the background turns dark and calls
# stand out.
SPECTROGRAM_FLOOR_PERCENTILE = 55
SPECTROGRAM_PEAK_PERCENTILE = 99.5
# Smallest span mapped to the full colour range. A clip of pure noise has only
# a few dB between floor and peak; stretching that to full contrast would
# paint the noise bright, so it stays dim instead.
SPECTROGRAM_MIN_RANGE_DB = 25.0
# Brightness curve applied before the colormap. A linear scale left quiet,
# distant calls (10-15 dB above the noise) in the dark lower part of the
# colormap; an exponent below 1 lifts low and mid levels (0.2 -> 0.35) while
# the floor stays black and the peak stays at full brightness.
SPECTROGRAM_GAMMA = 0.65


def render_spectrogram(audio, start_sec, end_sec, max_width=600, freq_bins=160):
    """Render a dB-scaled STFT spectrogram of audio[start:end] to PNG bytes."""
    if end_sec and end_sec > start_sec:
        audio = audio[int(start_sec * SAMPLE_RATE) : int(end_sec * SAMPLE_RATE)]
    elif start_sec:
        audio = audio[int(start_sec * SAMPLE_RATE) :]
    max_samples = SPECTROGRAM_MAX_SECONDS * SAMPLE_RATE
    if len(audio) > max_samples:
        audio = audio[:max_samples]
    if len(audio) < 512:
        audio = np.pad(audio, (0, 512 - len(audio)))
    # Remove any DC offset so the FFT's DC bin cannot dominate the image.
    audio = audio - np.mean(audio)

    n_fft, hop = 512, 256
    window = np.hanning(n_fft).astype(np.float32)
    n_frames = max(1, 1 + (len(audio) - n_fft) // hop)
    nbins = n_fft // 2 + 1
    frames = np.empty((n_frames, nbins), dtype=np.float64)
    for i in range(n_frames):
        seg = audio[i * hop : i * hop + n_fft]
        if len(seg) < n_fft:
            seg = np.pad(seg, (0, n_fft - len(seg)))
        spectrum = np.fft.rfft(seg * window)
        frames[i] = np.abs(spectrum)

    # Display ~250 Hz .. ~12 kHz: drop the DC/rumble bins (bottom-edge artifact)
    # while keeping the same upper frequency as before.
    lo = max(1, int(round(SPECTROGRAM_MIN_HZ / (SAMPLE_RATE / n_fft))))
    hi = nbins * 12 // 24  # unchanged upper bound (~12 kHz of the 24 kHz Nyquist)
    keep = frames[:, lo:hi]
    db = 20.0 * np.log10(keep.T + 1e-10)  # freq x time, low freq at row 0
    floor, peak = np.percentile(db, [SPECTROGRAM_FLOOR_PERCENTILE, SPECTROGRAM_PEAK_PERCENTILE])
    span = max(peak - floor, SPECTROGRAM_MIN_RANGE_DB)
    mag = np.clip((db - floor) / span, 0.0, 1.0) ** SPECTROGRAM_GAMMA
    mag = np.flipud(mag)  # low freq at the bottom

    # Resize to (freq_bins x width) with nearest-neighbour index sampling.
    h, w = mag.shape
    width = min(max_width, max(1, w))
    rows = np.linspace(0, h - 1, freq_bins).astype(int)
    cols = np.linspace(0, w - 1, width).astype(int)
    resized = mag[rows][:, cols]
    return _write_png(_apply_colormap(resized))


class Handler(BaseHTTPRequestHandler):
    analyzer = None  # set in main()
    range_model = None  # set in main()
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt, *args):  # quiet default access log
        pass

    def _send(self, code, payload):
        body = json.dumps(payload).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def _send_bytes(self, code, content_type, body):
        self.send_response(code)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/healthz":
            self._send(
                200,
                {
                    "ok": True,
                    "model": self.analyzer.model_name,
                    "labels": len(self.analyzer.labels),
                    "rangeModel": self.range_model.available(),
                    "highpassHz": self.analyzer.highpass_hz,
                },
            )
        else:
            self._send(404, {"error": "not found"})

    def do_POST(self):
        if self.path not in ("/analyze", "/spectrogram", "/species"):
            self._send(404, {"error": "not found"})
            return
        path = ""
        try:
            length = int(self.headers.get("Content-Length", "0"))
            req = json.loads(self.rfile.read(length) or b"{}")
            if self.path == "/species":
                self._species(req)
                return
            path = req.get("path", "")
            if not path:
                self._send(400, {"error": "missing 'path'"})
                return
            if self.path == "/analyze":
                min_conf = float(req.get("minConfidence", req.get("min_conf", 0.25)))
                overlap = float(req.get("overlap", req.get("overlapSeconds", 0.0)))
                detections = self.analyzer.analyze(path, min_conf, overlap)
                self._send(200, {"detections": detections})
            else:  # /spectrogram
                audio = read_wav_mono_48k(path)
                png = render_spectrogram(
                    audio,
                    float(req.get("startSec", 0.0)),
                    float(req.get("endSec", 0.0)),
                )
                self._send_bytes(200, "image/png", png)
        except FileNotFoundError:
            self._send(404, {"error": f"file not found: {path}"})
        except Exception as exc:  # noqa: BLE001 - report any error to the caller
            log(f"{self.path} error: {exc}")
            self._send(500, {"error": str(exc)})

    def _species(self, req):
        if not self.range_model.available():
            self._send(503, {"error": "range model not installed (meta-model.tflite)"})
            return
        try:
            lat, lon, week, threshold = parse_species_request(req)
        except (KeyError, TypeError, ValueError) as exc:
            self._send(400, {"error": f"invalid species request: {exc}"})
            return
        species = self.range_model.species(lat, lon, week, threshold)
        self._send(200, {"week": week, "threshold": threshold, "species": species})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model", required=True, help="path to BirdNET v2.4 .tflite audio model")
    parser.add_argument("--labels", required=True, help="path to label file (Scientific_Common per line)")
    parser.add_argument(
        "--meta-model",
        default="",
        help="path to the BirdNET range model (default: meta-model.tflite next to --model)",
    )
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=7667)
    parser.add_argument("--threads", type=int, default=3, help="tflite interpreter threads")
    parser.add_argument(
        "--highpass",
        type=float,
        default=DEFAULT_HIGHPASS_HZ,
        help="high-pass cutoff in Hz applied before analysis (0 = off)",
    )
    args = parser.parse_args()

    log(f"loading model {args.model} (labels: {args.labels}, threads: {args.threads}, "
        f"high-pass: {args.highpass} Hz)")
    started = time.monotonic()
    Handler.analyzer = Analyzer(args.model, args.labels, args.threads, args.highpass)
    log(f"model loaded in {time.monotonic() - started:.1f}s, "
        f"{len(Handler.analyzer.labels)} labels")

    meta_model = args.meta_model or os.path.join(os.path.dirname(args.model), "meta-model.tflite")
    Handler.range_model = RangeModel(meta_model, Handler.analyzer.labels)
    if Handler.range_model.available():
        log(f"range model available: {meta_model} (loaded on demand, released after 60 s idle)")
    else:
        log(f"no range model at {meta_model}; /species answers 503, the app stores all species")

    server = ThreadingHTTPServer((args.host, args.port), Handler)
    log(f"listening on http://{args.host}:{args.port}")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == "__main__":
    sys.exit(main())
