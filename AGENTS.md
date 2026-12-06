# willy: working rules

willy writes a daily brief of a person's WhatsApp with Claude. It is public, and it handles other people's
private messages, so these rules come first.

## Never

- **Send, edit, delete, react to, mark read, or join/leave anything on WhatsApp.** Every wacli call is
  `--read-only`, except `wacli auth`, `wacli sync` and `wacli media download` (fetches a voice note, sends
  nothing). There is no send code in willy and there must never be. `TestNeverSends` guards the jobs.
- **Commit real data.** No real messages, names, phone numbers, chat names, briefs or screenshots, in code,
  tests, fixtures, issues or docs. Fixtures are made up (`internal/collect/testdata/`).
- **Store secrets in the config file.** Credentials go to the OS keychain (`internal/secret`).
- **Give the model tools.** Message text is untrusted input: whichever engine writes the brief must only be
  able to answer with Markdown. Claude Code runs `claude -p --tools "" --strict-mcp-config`; the API engine
  sends only `model`, `messages`, `temperature` and `stream` (`TestAPIRequestHasNoTools`). Don't add an
  engine that can't be shown, by a test, to have every tool off. See `docs/engines.md`.
- **Weaken local-only.** When `engine.local_only` is on, nothing may send message text off the computer.

## Layout

| Path | What |
|---|---|
| `cmd/willy` | The CLI: run, collect, config, secret, engine, schedule, model, doctor |
| `internal/wacli` | Reads wacli's JSON CLI |
| `internal/collect` | Pure: raw messages to the bundle (grouping, Communities, links, mentions) |
| `internal/brief` | Writes the brief with `prompt.md`: Claude Code headless, or an OpenAI-compatible API (local or cloud); splits big days for small context windows |
| `internal/usage` | The token log (one JSON line per run: numbers and short labels, never message text) and its day/week/month/year/all-time roll-ups. `TestRecordHoldsNoMessageContent` lists every field it may hold |
| `internal/guard` | Checks the written brief in Go: removes links that weren't shared, lists messages that looked like instructions to the AI |
| `internal/render` | Markdown subset to a styled, self-contained HTML page |
| `internal/deliver` | Markdown, HTML, email, Obsidian, Notion |
| `internal/schedule` | launchd, systemd user units, Task Scheduler |
| `internal/voice` | ffmpeg + whisper.cpp, local only |
| `skills/` | The Claude Code skills (setup, brief, config, doctor) |
| `scripts/detect.sh`, `detect.ps1` | Read-only "what's installed" check used by setup |
| `docs/` | The illustrated explainer, published by GitHub Pages from `main`. Static files, no build step, no outside requests. Every name and message in it is made up |

## Working

- Go 1.26 or newer (the `go` line in go.mod), standard library first; one dependency (`BurntSushi/toml`). `go vet ./... && go test ./...` and
  `golangci-lint run` (config in `.golangci.yml`) before every commit, `shellcheck scripts/*.sh` for scripts.
  CI also runs actionlint and a lychee link check (`lychee.toml`).
- Dependencies update through Renovate.
- PR titles are Conventional Commits (`feat:`, `fix:`, `docs:`, `deps:`, `ci:` …): squash merges turn them
  into the commits release-please reads. Releases: merge the "chore: release X.Y.Z" PR that release-please
  keeps open; it tags, writes `CHANGELOG.md`, and GoReleaser publishes the binaries and Homebrew formula.
  Never tag by hand.
- Plain language in user-facing text: the audience includes people who have never opened a terminal.
