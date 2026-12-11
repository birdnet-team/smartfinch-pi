# BirdNET pipeline

As of: 2026-10-30. Full flow from audio capture to display. Code: `internal/birdnet/` (worker, queue, runner, persistence, retention), `deploy/birdnet/birdnet_server.py` (sidecar).

## The flow in 7 steps

```
1 Capture ──► 2 Segmentation ──► 3 BirdNET analysis ──► 4 Storage
                                                            │
        7 Frontend ◄── 6 Statistics ◄── 5 Spectrogram ◄────┘ (on demand)
```

### 1. Audio capture

The duty-cycle worker uses `audio.ALSARecorder` (`internal/audio/recorder.go`: `arecord`, USB microphone via `plughw:`, 48 kHz mono S16) to record a capture buffer of `record_seconds` length into the tmpfs directory (`SMARTFINCH_BIRDNET_TMPDIR=/run/smartfinch` – no SD wear). Then it pauses for `pause_seconds`, and the cycle starts again. The buffer path is put on a **bounded FIFO queue (depth 1)**; if the queue is full, the capture is discarded (`droppedJobs` counts up) – built-in rate limiting instead of a backlog.

### 2. Segmentation (analysis windows and overlap)

BirdNET v2.4 always analyzes a **fixed 3.0-second window** (144,000 samples at 48 kHz). The capture buffer is split into 3 s windows, never analyzed in one piece. `overlap_seconds` (0.0–2.5, default 0.0) controls the window overlap:

```
step_size = 3.0 s − overlap_seconds
```

| Overlap | Step | Windows per 15 s buffer | Relative inference cost |
|--------:|-----:|------------------------:|------------------------:|
| 0.0 s | 3.0 s | 5 | 1.0× (base) |
| 0.5 s | 2.5 s | 6 | ~1.2× |
| 1.0 s | 2.0 s | 7 | ~1.4× |
| 1.5 s | 1.5 s | 10 | ~2.0× |
| 2.0 s | 1.0 s | 13 | ~2.6× |
| 2.5 s | 0.5 s | 28 | ~5.6× |

Higher overlap catches calls at window boundaries but costs proportionally more inference. The UI warns above 1.5 s. **Recommendation for the Pi Zero 2 W: 0.0–1.0 s.** Which windows are stored is decided by the selection stage after the analysis (section 3a).

### 3. BirdNET analysis

The buffer path is sent to the sidecar via `POST /analyze`. The sidecar keeps the BirdNET v2.4 TFLite model loaded permanently (load time ~10 s, only once), splits the buffer into windows and runs the model **sequentially** per window (~1.3 s per 3 s window on the Pi Zero 2 W, never in parallel). Before inference, every window passes through a **high-pass filter** (100 Hz, 4th order, zero-phase via FFT; changeable with `--highpass <Hz>` in the service unit, `0` = off). BirdNET scales every window internally to full scale, so the level does not matter: in quiet recordings, rumble below 100 Hz (wind, footfall, mains hum) is the loudest part and, without the filter, produced Spotted Crake, pigeons and owls at 70–99 % in silence. Result: one detection per (window, species above `confidence_threshold`) with `startSec`/`endSec`. Species names come from the label file (`de.txt`; another language via `--labels` in the service unit) and are stored that way. They are displayed in the configured species name language (F-31): the app resolves them on read through the scientific name from `de.txt`/`en_us.txt` in the same labels folder (`internal/birdnet/names.go`); the stored name is only the fallback. Errors lead to exponential backoff in the Go worker.

### 3a. Selection before storing (as of 2026-11-25)

`Manager.selectDetections` filters the analysis result of a recording **before** a clip is written or anything is buffered in SQLite:

1. **Animal groups (F-56):** birds always; mammals, insects and amphibians only when switched on; humans and noises (Siren, Engine, …) never.
2. **Privacy (F-29):** windows with a detected human voice keep no recording, not even for a bird detected at the same time. The check sees all detections, including those the following filters discard.
3. **Species lists (F-26):** blocked species are discarded; in `allowlist` mode also all species that are not on the species list (a block wins). `SpeciesFilterFromConfig` builds the filter from `runtime.species_lists`, `Manager.filterBySpeciesLists` applies it (details below).
4. **Species filter by location and season (F-32):** with coordinates, it discards birds that the BirdNET range model does not expect there in this week (details below).
5. **Repeat interval (F-44):** per recording, the most confident window per species is kept. Within `repeat_cooldown_seconds` (default 0 = off; configurable under Settings → Analysis → Analysis) after the last stored detection of the same species, nothing is stored.

For scale: with 15 s recording, 5 s pause and overlap 0, a continuous noise yields up to 5 windows per 20 s cycle, i.e. ~900 detections per hour (with the old defaults of 30 s / 0 s even ~1200). With an interval of 60 s, at most one per minute remains. The counters `filteredDetections`, `speciesListFilteredDetections`, `rangeFilteredDetections` and `mergedDetections` in `/api/birdnet/status` show what has been discarded since the start.

**Species lists (F-26):** the lists only restrict: they run after the animal group filter and before the range filter and enable neither switched-off animal groups nor species discarded by the range filter. What they discard gets no DB row, no clip, no live push and no ring entry, and does not set a repeat interval. It is counted in `speciesListFilteredDetections` and in a statistic of discarded species (in memory only, since the start, at most 512 species; beyond that a new species replaces the one discarded least recently), from which the "Species lists" panel takes its counters and suggestions. The worker reads the config in every cycle, so changes take effect without a restart. Stored detections of affected species are **hidden, not deleted**: `SQLiteStore.SetSpeciesView` sets the blocked or allowed names at startup and after every save of the lists; `visible()` adds the condition to every list, statistics and species query (`json_each`, as with range hiding), and the hiding generation is part of the cache key of the cached queries. `SetHidden` (range hiding) replaces only its own part and leaves the lists alone. Individual fetches by ID (detail, audio, spectrogram, delete) stay reachable; the ring is filtered on output. A block never affects legacy rows without a scientific name; in `allowlist` mode they are hidden and are deleted along with the rest by "Delete hidden detections".

**Range model (F-32):** `meta-model.tflite` from the model folder takes `[latitude, longitude, week]` and returns an occurrence probability for all 6522 labels (sigmoid in the model, same label order as the audio model). BirdNET counts **48 weeks, four per month** (day 1–7, 8–14, 15–21, 22–end; `birdnet.BirdNETWeek`). A species counts as expected from `range_filter_threshold` (default 0.03). Flow:

- The sidecar (`POST /species`) loads the model only when needed and releases it again after 60 s without a request (so the up to 48 weekly lists for the display cost only one load); it caches the raw values per location and week (8 entries). Different thresholds therefore cost no inference.
- The worker fetches the list as soon as a bird needs to be judged and caches it for location, week and threshold (`rangeCache`); in practice one request per week. Saving the settings and the first status request after a restart preload it in the background.
- Only birds are filtered. For the few mammals, insects and amphibians the model has no eBird data; they have their own switches. **Checked (2026-11-17):** for all non-bird labels (including Dog, Apis mellifera, Human/noises), `meta-model.tflite` v2.4 returns at most 0.002 worldwide (grid 5°×10°, every 4th week; including Spring Peeper in Florida/Ithaca in June). Extending the filter to them would discard them everywhere, so only switch them off with the switches. A real location filter for other animal groups needs a different range model.
- **Fail-safe:** if the list is missing (no coordinates, sidecar without meta model → 503, old sidecar → 404, sidecar unreachable), nothing is discarded. Failures are cached for 2 min; saving retries immediately.
- **Display (option, as of 2026-10-22):** the filter affects only new detections. With `range_filter_hide_stored` (default off), `rangeview.go` additionally hides already stored birds that the list for the week **of their detection** does not expect (stored before the coordinates were set, or when no list was available) from all lists, counts, statistics and the overview – nothing is deleted. So a cuckoo from May stays visible in October. Flow: `SQLiteStore.SpeciesWeeks` counts the detections per species and BirdNET week (in SQL from the timestamp plus the Pi's current UTC offset), the manager fetches the lists for these weeks (cache `rangeCache.lists`, at most 48 per location and threshold; after the first failure only cached ones) and passes the keys to hide, `species|week`, to `SQLiteStore.SetHidden`. The read queries then filter with `json_each`; individual fetches (detail, audio, spectrogram) stay reachable. A pass runs 20 s after the start, every 30 min and after every save of the settings; option off, filter off or no coordinates shows everything again; without the option the pass does not ask the sidecar at all. `hiddenDetections`/`hiddenSpecies` in the status count what is hidden.

### 4. Storage

**Audio segments:** if retention is active (`retain_audio`), the worker extracts exactly that 3 s slice from the buffer for every window with a detection and writes it as its own clip to `SMARTFINCH_AUDIO_DIR` (`/var/lib/smartfinch/clips`). Several species in the same window share the clip. The capture buffer is always discarded – only the audio that actually matched the inference is stored (~288 KB per 3 s clip, mono 16 bit). Deliberately no audio compression (no runtime dependency; caps limit the storage).

**Retention janitor:** runs at startup, every 5 min and after every new clip. New recordings are always accepted; the janitor makes room through **eviction**:
1. Everything above the optional age cap (`audio_retention_days`, default 0 = off).
2. Then by `audio_cleanup_strategy` (`oldest` or `lowest_confidence`), until the optional count cap (`audio_max_clips`, default 0 = off) is met and the **storage reserve** is free again: `audio_min_free_percent` of the card (default 10 %), at least 1 GB, at most half the card. When it falls below, it deletes until reserve + 64 MB.
3. Orphaned files go first, the newest recording of each species last – and never for the reserve alone.

After a new clip, the janitor scans the directory only if a count cap is set or the reserve is undercut; the age cap applies in the 5-min run. Freshly stored clips are protected by a grace period until their DB row is written. After every eviction, `PruneSpectrogramCache` removes spectrogram PNGs without a recording; at startup additionally images of an older render style (file name without the current `spectrogramCacheSuffix`, currently `-v4.png`). Free space, reserve and usage are in `GET /api/birdnet/status` (`storage`).

**Metadata:** the timestamp of a detection is the **recording start** plus the window offset within the recording (before 2026-10-20 the recording end was wrongly used as the base; legacy data is `record_seconds` too late). Detections go through a buffered channel to a writer goroutine that **commits each immediately** (WAL, `synchronous=FULL`; whatever is pending at the same time, max. 64, shares one transaction) into SQLite (schema see `architecture.md` §5). The clip is written to the card with `fsync` beforehand. A detection that the live view shows thus also survives a crash or power failure right afterwards. In addition, a bounded in-memory ring holds the newest detections for the live view; it is filled from the DB at startup so the dashboard shows data immediately.

### 5. Spectrogram generation

On demand: on the first `GET /api/detections/{id}/spectrogram`, the sidecar (`/spectrogram`) renders a PNG from the 3 s clip and caches it under `SMARTFINCH_SPECTROGRAM_DIR`; subsequent calls return the cache file (~0.5 s first render, ~0.05 s cached). Renderer: STFT (n_fft 512, hop 256, Hann) in dB; the contrast ranges from the noise floor (55th percentile) to the 99.5th percentile of the clip, at least 25 dB – so quiet clips no longer turn almost black, a single click does not set the scale, and pure noise stays dark. Then a gamma curve (`SPECTROGRAM_GAMMA` 0.65) lifts quiet and medium levels (20 % of the scale → 35 % brightness) so that distant calls become visible; the floor stays black, the peak fully bright. Color scale "Fern & Sun" in the colors of the UI (F-81): almost black `#12100d` → moss → fern green → sun yellow → cream, 5 stops linear (`_CMAP`); the first color is also the frame `--color-spectrogram-bg`. When the render style changes, `spectrogramCacheSuffix` (`detections.go`, currently `-v4.png`) and the `?v=` of `spectrogramURL` (`api.js`) are bumped along with it; PNG only with numpy + zlib (no Matplotlib/PIL), exactly 160 frequency scanlines, no axes. Shown from `SPECTROGRAM_MIN_HZ` (250 Hz) upwards – DC/rumble bins below are hidden (fixes the former bottom-edge artifact; the DC offset is removed before the STFT). Rumble below 250 Hz is therefore not visible in the image, even if it makes up most of the energy. Rendering is capped at 12 s of audio.

### 6. Statistics update

No separate pipeline stage: statistics are aggregated from SQLite on request (time buckets daily/weekly/monthly/yearly, species totals, top species) and **cached for 60 s**, so dashboard polling does not scan the table constantly. New detections appear in the statistics at the latest after the cache TTL (≤ 60 s).

### 7. Display in the frontend

The pages read exclusively through the API (`api.js`): Home (6 newest), All detections (paginated), Statistics (heatmap, calendar, buckets), Species (list and species page, F-66). Audio is streamed via `GET /api/detections/{id}/audio` (HTTP Range) and normalized for playback (`internal/web/clipaudio.go`: 99.9th percentile of the magnitudes to −1 dBFS, gain max. +30 dB, above that a soft tanh limiter; quiet clips become audible, a click does not block the gain; clip on the card and BirdNET analysis unchanged, `?raw=1` returns the original; ~0.5 ms per 3 s clip on the desktop); the `<audio>` element is created only on the first play. Spectrograms load lazily on scroll (shared IntersectionObserver, max. 2 in parallel). Every card offers delete (detection + clip + PNG), audio-only delete and blocking the species (F-26).

## Worker status and health

- `GET /api/birdnet/status`: `processedWindows` (rises roughly every cycle length), `droppedJobs`, `lastError`, `lastCaptureRms` (> 0.003 = the microphone hears something; ~0.0003 = level muted → `amixer -c 0 sset Mic 16 && sudo alsactl store`).
- `GET /api/birdnet/health`: `ready`, `runnerConfigured`, `microphoneReady`.
- `GET /api/birdnet/logs`: latest worker errors.
- Sidecar: `GET http://127.0.0.1:7667/healthz` → `{"ok": true, "labels": 6522, ...}`.

## Pipeline environment variables

| Variable | Meaning | Default in code | Pi (`smartfinch.service`) |
|---|---|---|---|
| `SMARTFINCH_BIRDNET_URL` | Sidecar address (HTTP runner) | `http://127.0.0.1:7667` | same |
| `SMARTFINCH_BIRDNET_CMD` | External CLI runner (overrides the sidecar) | – | – |
| `SMARTFINCH_BIRDNET_TMPDIR` | Capture directory | `<os.TempDir>/smartfinch-birdnet` | `/run/smartfinch` (tmpfs) |
| `SMARTFINCH_AUDIO_DIR` | Persistent clips | `data/clips` | `/var/lib/smartfinch/clips` |
| `SMARTFINCH_SPECTROGRAM_DIR` | PNG cache | `data/clips/.spectrograms` | `/var/lib/smartfinch/clips/.spectrograms` |
| `SMARTFINCH_SPECIES_LABELS_DIR` | BirdNET label files for the species names (F-31) | `data/BirdNET_v2.4_tflite_fp16/labels` | `/opt/smartfinch/birdnet/model/labels` |
| `SMARTFINCH_DB` (alias `_DB_PATH`) | SQLite path | `data/smartfinch.db` | `/var/lib/smartfinch/smartfinch.db` |
| `SMARTFINCH_BIRDNET_MODEL`, `_LABELS` | Model/labels of the in-process TFLite runner (linux+cgo only, §3.3 `architecture.md`) | – | – |
| `SMARTFINCH_AUDIO_RETAIN` | Overrides the "Keep audio" setting | – | not set |
| `SMARTFINCH_BIRDNET_ENABLED/RAW/MIN_CONF/RECORD/PAUSE/MAXQUEUE`, `SMARTFINCH_AUDIO_MAXCLIPS/MAXAGE_HOURS` | Runtime overrides for tests | – | not set |

General variables (address, config, system mode): `deployment.md`.

## End-to-end test

Play a known bird recording close to the microphone, or send a WAV directly to the sidecar (excludes the acoustic path):

```sh
curl -s -X POST http://127.0.0.1:7667/analyze \
  -H 'Content-Type: application/json' \
  -d '{"path": "/tmp/blackbird.wav", "minConfidence": 0.5}'
```

A clean Turdus merula reference recording must return "Amsel" (the German label from `de.txt`) with confidence > 0.9. Live detections appear on the home page within ~30 s.

Check the range model directly (Berlin, 4th week of October = week 40):

```sh
curl -s -X POST http://127.0.0.1:7667/species \
  -H 'Content-Type: application/json' \
  -d '{"latitude": 52.52, "longitude": 13.4, "week": 40, "threshold": 0.03}'
```

Expected: Eurasian Blackbird, European Robin, Great Tit and others with high values, no North American species. `/healthz` reports `"rangeModel": true` when `meta-model.tflite` is installed.
