# Contributing to Smartfinch Pi

Thanks for helping. This file covers the practical steps. The binding rules for every change (patterns, bans, tests, naming, language, documentation duties, Definition of Done) are in [`documentation/agent-guidelines.md`](documentation/agent-guidelines.md); they apply to people and AI agents alike. [`AGENTS.md`](AGENTS.md) is the short entry point for agents and says which document to read for which task.

## Reporting problems and ideas

- **Bugs and ideas:** open a [GitHub issue](https://github.com/birdnet-team/smartfinch-pi/issues/new/choose). For a problem on a device, use the "Problem report" form and paste the report from Settings → Feedback → "Copy report".
- **Security vulnerabilities:** do not open a public issue. Follow [`SECURITY.md`](SECURITY.md).

Issues are public. Do not post names of people, addresses, Wi-Fi names or passwords.

## Prerequisites

- Go, version from [`go.mod`](go.mod) (currently 1.25).
- A POSIX shell with `curl`, `unzip` and `sha256sum` for the scripts under `deploy/` (on Windows: Git Bash or WSL).
- Optional: Docker and `make` for the Docker-based ARM builds and `make deploy-pi`; a Raspberry Pi with a USB microphone to test capture and analysis.

## Run locally

In the repository root:

```sh
go run .
```

The app listens on `http://localhost:8080` and runs in **safe mode**: OS actions (Wi-Fi, hostname, restart, update) are simulated, so no Pi is needed. The configuration is stored in `data/smartfinch-config.json` (runtime state, not versioned; created with defaults on the first save). A Docker variant is in [`documentation/deployment.md`](documentation/deployment.md#local-development-docker-amd64).

Without the BirdNET sidecar and a microphone, the capture worker produces no detections; the UI and API still work.

## Get the BirdNET model

The model is not in the repository: it is licensed under CC BY-NC-SA 4.0 (see [`NOTICE`](NOTICE)) and must not be committed. Fetch it from Zenodo; the script checks every file against pinned checksums:

```sh
sh deploy/release/fetch-model.sh data/BirdNET_v2.4_tflite_fp16
```

`data/BirdNET_v2.4_tflite_fp16/` is in `.gitignore`. The model is needed only to install the sidecar on a Pi ([`deployment.md`](documentation/deployment.md#installing-the-birdnet-sidecar-once-per-device)).

## Test on a Pi

Build, upload, install, restart and verify in one step:

```sh
make deploy-pi PI_HOST=raspberrypi.local PI_USER=admin
```

On Windows without `make`: `powershell -ExecutionPolicy Bypass -File .\deploy\deploy-pi.ps1 -PiHost raspberrypi.local -PiUser admin`. Details, the one-time sidecar installation and verification commands: [`documentation/deployment.md`](documentation/deployment.md).

## Checks before a pull request

All must pass; CI runs the same, plus a syntax check of the deploy scripts and cross-builds for arm64 and armv7 with `CGO_ENABLED=0`:

```sh
gofmt -l .        # no output
go vet ./...
go test ./...
go build ./...
```

If you changed a script under `deploy/`, also run `sh -n` on it. Tests must not need hardware: test OS-dependent logic against the safe-mode adapter. Bug fixes get a regression test.

## Documentation and changelog

Every change updates the documentation in the same pull request (`agent-guidelines.md` §2):

- `documentation/features.md`: the affected `### F-xx` section and the status list at the top. New features get the next free `F-xx` ID.
- The affected architecture file: `architecture.md`, `birdnet-pipeline.md`, `api.md` (mandatory for new or changed endpoints) or `deployment.md`.
- `documentation/changelog.md`: a new entry at the top, in the format from its header.

`features.md` and `changelog.md` are large: read the status list and the one section you need, not the whole file.

## Language and commits

- Everything in the repository and on GitHub is English: code, comments, docs, commit messages, branch names, pull requests, issues. German is allowed only for product content (`internal/i18n/locales/de.json`, German species or place names, test fixtures for German input).
- UI texts are never hard-coded: add them to `internal/i18n/locales/en.json` and `de.json`.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/) with the feature ID at the end, e.g. `feat(web): link the feedback tab to GitHub issues (F-84)`.

## Pull requests

Branch from `main`, keep one topic per pull request, and describe what changed, why, and how you verified it (tests; for Pi-relevant changes the hardware check or the note "not verified on hardware").

## License

By contributing, you agree that your contribution is licensed under the [MIT License](LICENSE), like the rest of the code.
