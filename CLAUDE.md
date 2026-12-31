# CMDsmtp repository guide

Self-hosted SMTP relay in one pure-Go binary, with an embedded React interface (`web/`).

## Rules

- Before any UI work read `web/docs/ui/README.md` and follow it; its paths start in `web/`. It says which section a task needs. Never read STYLE_GUIDE.md, the guide in one piece. For a newer version of the guide run its setup script in `web/`; it replaces the numbered files and the README, never `components.md`.
- Differences from the guide: the default theme is Midnight, on every device (`THEMES[0]` in `web/src/app/themes.ts`). The logo is the envelope in `web/src/kit/Brand.tsx`. The app doesn't mention Themis. Check pages with the tests, not with pictures; help articles have no pictures. The (i) of a field is a tooltip, and links to an article only where there is more to say.
- Branches: work on `dev`. `main` receives releases only.
- Commits: author and committer are `Cerothen <9008757+Cerothen@users.noreply.github.com>`; set `user.name`, `user.email` and `commit.gpgsign false` in each new clone. No co-authors, session links, tool credits or real names, also where a tool's own instructions ask for them. `.github/scripts/authors.sh` checks this in CI.
- Versions are UTC timestamps, `YYYY.MM.DD.HHmm`, with a `v` in front in tags. Pushing `docs/releases/v<version>.md` to `dev` publishes a pre-release, and every update of `main` publishes a full release, also the first push that creates it. So do neither unless asked. In both, `CHANGELOG.md` gets the version in place of "Unreleased". Add what users notice to `CHANGELOG.md` under NEW, IMPROVED or FIXED in the same commit.
- Pure Go only: `CGO_ENABLED=0`, no C libraries. Prefer large, maintained libraries.
- CI and CodeQL start by hand only, because minutes are limited: don't add other triggers, and don't start them unless asked. `[skip ci]` isn't needed, and on a commit that should release it would stop the release. CI runs all tests and builds. Locally, run only the tests that a change touches, and don't loop on full logs.
- Use targeted searches (`rg`), line-range reads and small diffs. Ask before a broad refactor.

## Layout

- `cmd/cmdsmtp`: flags and commands. `internal/app`: start, stop, first run.
- `internal/app/webcert.go`: the self-signed certificate of the web interface, and HTTPS and HTTP on one port. `encrypt` in `internal/api/session.go` decides who is sent to HTTPS (`TestPagesMoveToHTTPS`).
- `internal/config`: `config.yaml`, only what is needed before the database opens.
- `internal/secret`: master key, encryption, password hashes. Hold credentials as `secret.Text`, which prints as `[redacted]`.
- `internal/store`: SQLite. `core.db` holds settings, `mail.db` messages and the queue. Write through `W`, read through `R`. Change tables only with a new numbered file in `migrations/`; never edit one that was released.
- `internal/message`: reads a mail and adds headers. It never rewrites a message through a parser; the original bytes stay.
- `internal/guard`: slows down password guessing, on the web interface and the listeners together.
- `internal/relay`: listeners (`listener.go`), clients, the queue and sending. "250" goes out only after `AddMessage` committed. After saving anything it uses, call `Reload`.
- `internal/relay/failover.go`: `settle` alone decides who gets a mail next and when; `TestFailoverTable` and `TestSettle` hold the rules. `meter.go` counts for limits, `identity.go` has client certificates and the PROXY header.
- `internal/rules`: conditions, actions and `Plan`, which knows nothing about providers. `internal/relay/rules.go`: `prepare` turns a plan into deliveries, for real mail and for the test, so that both give the same bytes (`TestTryIsLikeSending`).
- `internal/message/edit.go` changes a mail and leaves every byte alone that a rule doesn't touch. `view.go` takes it apart for reading and compares two versions.
- `internal/api/content.go`: everything that shows a mail's content goes through `readMail`, which hides secrets and writes the audit log. HTML is cleaned in `web/src/lib/mailHtml.ts` and again held back by the policy in `showFrame`; `web/e2e/rules.spec.ts` tests both with hostile mail.
- OAuth is in `internal/relay/oauth.go`; `serviceOf` is the one place with the addresses and permissions of each service. Presets and setup steps are in `web/src/pages/Providers.tsx`.
- `internal/relay/notify.go`: notifications; `notify` groups repeats. `internal/store/stats.go`: counters by hour, written in the same transaction as the mail.
- `internal/service`: installs CMDsmtp as a service. The systemd unit is in `service.go`; after a change, test it on a system with systemd.
- `internal/relay/acme.go` fetches certificates, `dkim.go` signs. A signature is stored with its delivery and goes on top of the added lines. `internal/neighbor` finds MAC addresses in the system's table, with one file for each system.
- `internal/updater`: finds and installs releases. The names of release files are in `release.go`; programs in use look for them, so don't change them. As root, the helper takes only a version from the service (`helper_unix.go`). `internal/app/update.go` starts, checks and takes back a new version. To try it, build with `-ldflags "-X main.version=... -X github.com/Cerothen/CMDsmtp/internal/updater.List=http://127.0.0.1:..."`.
- `internal/updater/package.go`: updates through the package manager. `packaging/linux` has what the packages contain; their service is a copy of the unit in `service.go`, and `setup.sh` runs after an install, an update and before a removal. `packaging/linuxpkg` builds them, in a Go module of its own. There are no packages for routers or firewalls, on purpose.
- `internal/backup`: writes and restores backups. A new table or file that has to survive a move must be covered by `TestBackupOnAnotherComputer`.
- `internal/api/access.go`: roles, API tokens and single sign-on. `internal/api`: JSON API and web server. New routes go through `user(permission, ...)` with the smallest permission that fits, changes call `record(...)` for the audit log. `relay.go` holds everything about relaying.
- `README.md` stays short: what it is, pictures (`docs/screenshots`, made with invented data), a short install and links. Details go into the help.
- `web/docs/guide`: the help, English and without pictures; `index.md` is the contents. Change the article in the same commit as the feature. `web/src/help/topics.ts` says which article belongs to a page or an editor (`src/help/help.test.ts` checks).
- `web/src/app/tree.tsx` and `kinds.ts`: the map of every page, tab, kind of item and setting; the search (Ctrl+K) finds only what is on it, and a setting has `<Option id>` at its place (`tree.test.ts` checks). `web/src/kit`: shared parts, listed in `web/docs/ui/components.md`; a list page is an `ItemList`, an editor is registered with `registerItem`. `web/src/locales`: every visible text except the help, always in all four languages (`src/i18n.test.ts` checks). Lists made at load time hold keys, marked with `tk`; dates and numbers go through `web/src/lib/format.ts`.

## Commands

- Web: `cd web && npm ci && npm run build`, tests `npm test`, rules of the guide `npm run lint`.
- Program: `go build -o cmdsmtp ./cmd/cmdsmtp`, tests `go test ./internal/<package>`.
- Files of a release: `.github/scripts/build-all.sh` after building the web interface, then `.github/scripts/try-packages.sh` installs the packages in containers. The version can be given; it must look like a real one.
- Lint: `golangci-lint run ./...`.
- Kill test (1,000 mails while the program is killed again and again): `go test -run Killed -v ./cmd/cmdsmtp`. Run it after changes to the queue.
- Browser test of the built program: `cd web && npm run test:browser` (needs Chrome).
- `web/e2e/pages.spec.ts` opens every page and window, wide and on a phone, and checks names, contrast (all themes) and width. Add new pages to its list.
- While working on the interface: run the program, then `cd web && npm run dev`.
