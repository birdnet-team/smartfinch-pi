# Agent guidelines

Binding rules for all changes to the Smartfinch Pi project – by human developers and AI agents. When convenience and these rules conflict, the rules win. As of: 2026-12-01.

## 1. Changes

1. **Never bypass the architecture rules.** The principles from `architecture.md` §2 are binding: UI responsiveness first, SD card protection, queue decoupling, OS boundary only through `internal/system`/`internal/audio` (only they start programs; the single exception is the external analysis command in `internal/birdnet/io.go`), no heavy dependencies.
2. **Reuse existing patterns, no duplicates.** Before every new component, check whether something suitable exists:
   - API call? Only through `api.js` – never a direct `fetch` in pages/components.
   - Show a detection? Use `detection.js`, never build a second card.
   - Panel/pager/spinner/empty state? `widgets.js`.
   - New page? Module under `pages/` + entry in the route table in `nav.js`.
   - OS action? Add a method to the system adapter (with safe-mode simulation), never `exec` from handlers. ALSA access (discovery, capture) belongs in `internal/audio`.
   - DB access? Through the SQLite store/`DetectionPersister`; writes always asynchronous through the writer channel, never directly from the worker.
3. **Specific bans:** no frontend framework or build step; no cgo in production builds (`CGO_ENABLED=0`); no new Python dependencies in the sidecar without a documented reason; no synchronous single-row INSERTs in SQLite; no unbounded queues or buffers; no secrets (Wi-Fi/AP passwords) in config or logs; no external CDN resources (offline requirement).
4. **Schema changes** only additively through the `sqliteMigrations` list (`ALTER TABLE ADD COLUMN` with `DEFAULT`); never change existing migration entries (see `architecture.md` §5.3).
5. **New endpoints** follow the pattern `/api/<resource>` (see `api.md`) and validate input in the handler; keep use-case logic out of handlers where possible (do not grow existing debt).
6. **Technical debt** (`architecture.md` §9) must not grow: no inline scripts in the HTML shells, no hard-coded UI texts (tests check this), no new accessibility violations.

## 2. Documentation

Every new or changed function is documented **in the same change set** (PR/commit series). Update at least:

1. `features.md` – status/content of the affected feature, also in the status list at the top of the file (new features get the next free `F-xx` ID with all four mandatory sections and a line in the status list).
2. The relevant architecture file – `architecture.md`, `birdnet-pipeline.md`, `api.md` (new/changed endpoints are mandatory there) and/or `deployment.md` (new env variables, services, build steps).
3. `changelog.md` – insert an entry at the top (format in the file header): date, change, reason, verification.
4. `guide/` – when the change alters what a person setting up or using a station sees or does (wizard, settings, UI texts quoted there, defaults, install and update flow, troubleshooting). The guide is written for non-developers: plain language, no internals, UI texts quoted from `en.json`.

Documentation describes the current state: outdated content is deleted, not commented out or marked as "old". Whoever finds a contradiction between code and docs fixes the docs in the same change.

## 3. Tests

1. New functions need matching tests in the affected package (`*_test.go` next to the code; existing pattern: tests in `internal/audio`, `internal/birdnet`, `internal/config`, `internal/i18n`, `internal/system`, `internal/update`, `internal/web`).
2. Before finishing, these must be green locally: `gofmt -l .` (no output), `go test ./...`, `go build ./...`, `go vet ./...`. CI checks the same steps.
3. Test OS-dependent logic against the safe-mode adapter – tests must not need hardware or a real NetworkManager.
4. Bug fixes get a regression test that reproduces the bug without the fix.
5. Pi-relevant changes (pipeline, performance): run the verification steps from `deployment.md` or `birdnet-pipeline.md`, or note explicitly in the changelog that they are "not verified on hardware".

## 4. Naming

| Area | Convention | Examples |
|---|---|---|
| Go packages | short, lower case, one domain | `internal/birdnet`, `internal/audio` |
| Go types/interfaces | PascalCase; interfaces named by capability | `DetectionPersister`, `SQLiteStore`, `Runner` |
| Frontend modules | lower case, one word or hyphenated; pages under `pages/` | `detection.js`, `pages/statistics.js` |
| CSS | component files under `styles/components/`, tokens under `styles/tokens/` | `app-shell.css` |
| API routes | `/api/<resource>` plural, kebab-case, sub-resources via `{id}` | `/api/detections/{id}/spectrogram` |
| JSON API fields | camelCase | `confidenceThreshold`, `audioMaxClips` |
| Config fields (JSON file) | snake_case | `audio_cleanup_strategy`, `overlap_seconds` |
| DB columns | snake_case | `scientific_name`, `is_favorite` |
| Env variables | `SMARTFINCH_` prefix, SCREAMING_SNAKE | `SMARTFINCH_AUDIO_DIR` |
| systemd services | `smartfinch*.service`, `birdnet-server.service` | – |
| Feature IDs | `F-xx`, sequential, never reused | `F-23` |

Do not add inconsistency: new names follow this table, even where some old code deviates.

## 5. Code quality

Before finishing any change, check:

1. **Readability:** clear names, short functions, comments explain why rather than what.
2. **Encapsulation:** domain logic in the right package; HTTP handlers thin; OS access only behind adapters.
3. **Reusability:** shared code in `widgets.js`/`dom.js` or shared Go helpers instead of copies.
4. **Performance (Pi Zero 2 W, 512 MB):** keep to the budgets from `architecture.md` §8; aggregations index-backed and cached; no unnecessary polling loops; images/audio lazy.
5. **Responsiveness:** check the UI at the three breakpoints (<1024, ≥1024, ≥1600); no blocking of the HTTP server by long operations.

## 6. Language

1. **Everything in the repository is English:** documentation, changelog entries, code comments, identifiers, log and error messages, test names.
2. **Everything on GitHub is English:** commit messages, branch names, pull request titles and descriptions, issues, review comments. Commit messages follow Conventional Commits (`type(scope): subject`, e.g. `fix(deploy): …`, `feat(web): …`) with the feature ID at the end, e.g. `(F-83)`.
3. **Exceptions** are product content only: UI strings in `internal/i18n/locales/de.json`, data such as German species or place names, and test fixtures that check German input. When docs quote a UI text, they quote the English one from `en.json`.

## 7. Workflow (checklist)

1. Check the status list at the top of `features.md`, then read only the `### F-xx` section: does the feature/an ID exist? Are dependencies met?
2. Read only the affected sections of the architecture docs (`architecture.md`, if needed `birdnet-pipeline.md`, `api.md`).
3. Implement according to §1–§6; use existing patterns.
4. Write/update tests; `gofmt -l . && go test ./... && go vet ./... && go build ./...`.
5. Update documentation (§2) and add to `changelog.md`.
6. Check the feature's acceptance criteria in `features.md` against the result; set the status (✅/🔶).

**Definition of Done:** acceptance criteria met · tests green · docs + changelog updated · no new violations of §1–§6.
