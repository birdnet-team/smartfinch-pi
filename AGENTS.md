# Agent instructions

## Communication style

- Be concise and direct. Skip filler, pleasantries and hedging.
- Use exact technical terms. Prefer complete, tight sentences over long explanations.
- Be explicit and unambiguous for security warnings, confirmations of irreversible actions, and multi-step instructions.
- Write code, commit messages and pull requests in normal, conventional style.

## Language

Everything written into the repository or its GitHub project is English: documentation, changelog entries, code comments, identifiers, log and error messages, test names, commit messages, branch names, pull request titles and descriptions, issues and review comments. Commit messages follow Conventional Commits (`fix(deploy): …`, `feat(web): …`) with the feature ID at the end, e.g. `(F-83)`.

German is allowed only where it is product content: UI strings in `internal/i18n/locales/de.json`, data such as German species or place names, and test fixtures that check German input. The language of the chat with the user is independent of this rule.

## Project

Smartfinch Pi: offline BirdNET bird detector for the Raspberry Pi (reference: Pi Zero 2 W, 512 MB). One Go binary (web UI, JSON API, capture worker; module `github.com/birdnet-team/smartfinch-pi`) plus a Python TFLite sidecar (`deploy/birdnet/`). Frontend: native ES modules in `internal/web/static/`, no build step. Docs are English, in `documentation/`.

## Rules

Before changing code, read `documentation/agent-guidelines.md` (binding: patterns, bans, tests, naming, language, doc duties, Definition of Done).

Before finishing, all must pass (CI runs the same plus arm64/armv7 cross-builds with `CGO_ENABLED=0`):

```sh
gofmt -l .        # no output
go vet ./...
go test ./...
go build ./...
```

## Read on demand

Do not read all docs up front. Read only what the task touches:

| Task touches | Read |
|---|---|
| HTTP endpoints | `documentation/api.md` |
| Packages, frontend modules, DB, config, auth | the matching section of `documentation/architecture.md` |
| Capture, inference, filters, retention, spectrograms | `documentation/birdnet-pipeline.md` |
| Build, deploy, systemd, env vars | `documentation/deployment.md` |
| Anything that stores or sends data | `documentation/privacy.md`, and `documentation/guide/privacy-notice.md` if users would notice |
| What a user sees or does: wizard, settings, UI texts, update and install flow, defaults | the matching page of `documentation/guide/` (index in its `README.md`) |
| A feature | status index at the top of `documentation/features.md`, then only its `### F-xx` section |
| Changelog entry | add it at the top of `documentation/changelog.md`; the format is in its header, older entries are not needed |

`vision.md` only for product questions. `internal/web/static/app/map-data.js` is generated (~160 KB); never read or edit it by hand.
