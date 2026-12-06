# willy

[![The illustrated explainer: why willy exists, what it does, how it works, the warnings, and how to install it](assets/explainer-badge.svg)](https://agentic-incubator.github.io/willy/)

[![CI](https://github.com/agentic-incubator/willy/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/agentic-incubator/willy/actions/workflows/ci.yml)
[![Go 1.26+](https://img.shields.io/badge/go-1.26%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**A daily brief of your WhatsApp, written by the AI you choose.** Every morning willy reads the last 24 hours of your
1:1 chats, groups, Communities and Channels from a private copy on your own computer, and hands you one
organized page: what needs you, dates and deadlines, what each group talked about, voice notes as text, and
every link that was shared. It only ever reads. It never sends a message.

> [!WARNING]
> willy reads WhatsApp through [wacli](https://github.com/openclaw/wacli), an unofficial client that links
> to your account the way WhatsApp Web does. WhatsApp's terms don't allow unofficial clients, and WhatsApp
> [can temporarily or permanently ban](https://faq.whatsapp.com/1217634902127718) accounts that use them.
> Reading only is the lowest-risk use, but the risk is not zero. Decide whether it's worth it for you.

## What you get

- **Needs you** first: questions aimed at you, mentions, and 1:1 chats waiting for your reply.
- **Dates and deadlines** pulled from every chat, with real dates.
- **Communities** with their Announcements and groups, then other **groups**, **1:1 chats** and **Channels**
  (Channel posts appear when wacli has synced them; see [Good to know](#good-to-know)).
- **Voice notes** transcribed on your computer (whisper.cpp). Audio never leaves it.
- **Links shared**, deduplicated, with who shared them where.
- Delivered as a **Markdown** file (default), a styled **HTML** page, an **email** to yourself,
  an **Obsidian** note, or a **Notion** page. Pick any mix.
- Written by **Claude** through your subscription (the default), by **a model on your own computer**
  (LM Studio, Ollama or llama.cpp) so nothing leaves it, or by another provider's API. See
  [choosing who writes the brief](docs/engines.md).
- At **6:00 AM** your time by default. If your computer was asleep at that time, the brief runs when it
  wakes, and still covers the 24 hours up to 6:00 AM.

## Install

You need:

- A Mac with macOS 15 or newer, Linux, or Windows 10 or 11. Windows is new: it passes the automatic
  install checks, but hasn't had much real-world use yet.
- WhatsApp on your phone.
- [Claude Code](https://code.claude.com/docs), signed in with your Claude subscription. It runs setup, and
  writes the brief unless you [choose a model on your computer](docs/engines.md) instead.

### The easy way: let Claude do it

In Claude Code:

```text
/plugin marketplace add agentic-incubator/willy
/plugin install willy@willy
/willy:willy-setup
```

(`/willy-setup` works too, unless another command already has that name. You can also just say
"set up willy".)

Setup checks what's already on your computer and installs only what's missing, asking first. Then it links
WhatsApp with a QR code, asks how you want your brief, schedules it, and does a test run.

### By hand

With [Homebrew](https://brew.sh) on a Mac or Linux:

```sh
brew install openclaw/tap/wacli agentic-incubator/tap/willy   # also installs ffmpeg and whisper.cpp
```

Without Homebrew, download willy for your computer from the
[latest release](https://github.com/agentic-incubator/willy/releases/latest) and check it against that
release's `checksums.txt`, then install [wacli](https://github.com/openclaw/wacli/releases) the same way.
Or build willy from source with [Go](https://go.dev/dl/) 1.26 or newer:
`go install github.com/agentic-incubator/willy/cmd/willy@latest`.

Then set it up:

```sh
wacli auth                         # scan the QR code: WhatsApp > Settings > Linked devices > Link a device
willy model download               # voice-note model (about 150 MB; "small" is about 500 MB and more accurate)
willy config set brief.formats markdown,html
willy schedule install             # background sync + the 6 AM brief
willy run --now --dry-run          # try it
```

## Everyday commands

| Command | What it does |
|---|---|
| `willy run --now` | Write and deliver a brief for the last 24 hours, now |
| `willy run --now --hours 72` | Catch up on the last three days |
| `willy doctor` | Check everything and say what to fix |
| `willy engine show` | Who writes the brief, and where your messages go; switch with `willy engine use` ([guide](docs/engines.md)) |
| `willy engine test` | Write a brief from a made-up day, to check the model works |
| `willy usage` | See how many tokens your briefs use: today, this week, this month, this year, all time |
| `willy config show` | See your settings; change them with `willy config set` or `/willy:willy-config` |
| `willy secret set email-password` | Save the email app password (or `notion-token`) in your keychain |
| `willy schedule show` | See when the jobs run |
| `willy schedule uninstall` | Stop the background jobs |

## Choose which chats go in the brief

By default every chat with new messages is read, including archived and muted ones. To leave some out:

```sh
willy config set brief.exclude_chats "*padel*, Old Reunion"   # never read these
willy config set brief.include_chats "Family, Work*"          # or: read only these
willy config set brief.skip_archived true                     # leave out chats you archived in WhatsApp
willy config set brief.skip_muted true                        # leave out chats that are muted right now
```

- willy keeps the newest 300 messages of each chat in a brief (change it with
  `willy config set brief.max_messages_per_chat 500`); a 24-hour window rarely comes near that.
- Archived and muted status come from wacli's copy, so a change you make on your phone shows up after the
  next sync.
- Names ignore capital letters, and `*` stands for any text, so `*padel*` covers every chat with "padel" in
  its name. A name that is also a Community covers all the groups inside it.
- `exclude_chats` wins over `include_chats`. Clear a list with an empty value: `willy config set brief.exclude_chats ""`.
- Names with a comma in them can't be set from the command; put them in the settings file as a list.
- Check what's left with `willy collect`, which prints what the model would read, without asking a model.

Chats you leave out are never sent to the model, and willy never downloads their voice notes. They are
still in wacli's copy on your computer, because the background sync stores everything.

## How many tokens does it use?

Every brief adds one line to a small log on your computer, and `willy usage` adds it up:

```sh
willy usage                      # today, this week, this month, this year, all time, and a split by engine
willy usage --by day             # one row per day (also: week, month, year; --last 30 for more rows)
willy usage --json               # the same numbers for a spreadsheet or a script
```

- It works whichever engine writes the brief. On a **Claude subscription** there is no per-token bill:
  the tokens count toward your plan's limits, and the **At API prices** column shows what the same use
  would cost on the pay-per-token API. With a **paid API** the provider bills those tokens. With a
  **local model** they cost nothing but your computer's time.
- Claude Code and most API servers report their own token counts. When a server doesn't (some local ones),
  willy estimates from the size of the messages and marks those figures with `~`.
- Tokens in is everything the model read, including text its provider cached. Part of every brief is a fixed
  cost: willy's instructions plus Claude Code's own setup, roughly 4,000 to 5,000 tokens in our tests, and
  more if your own Claude Code settings (global instructions, for example) are long. willy runs Claude Code
  from an empty folder, so a project's `CLAUDE.md` is never added. The rest grows with how many messages
  you got.
- The log holds numbers only: the day, which engine and model, message and chat counts, token counts, how
  long the model took. No messages, no names, no chat names, no briefs. It lives in
  `~/.local/share/willy/usage.jsonl`. Delete it to start over, or turn it off with
  `willy config set usage.track false`.

## Where things live

| What | Where |
|---|---|
| Your briefs | `~/Documents/willy/YYYY-MM-DD.md` (and `.html`), or your Obsidian vault |
| Settings | `~/.config/willy/config.toml` |
| Token log | `~/.local/share/willy/usage.jsonl` (numbers only) |
| WhatsApp copy | wacli's store: `~/.wacli` on a Mac, `~/.local/state/wacli` on Linux |
| Logs | `~/Library/Logs/willy` on a Mac, `~/.local/state/willy/logs` on Linux |

## Privacy

- Your messages are copied to a database on your computer, in wacli's store. It stays there until you
  delete it (it's capped at 4 GB by default).
- Each morning, the last 24 hours of message text and voice-note transcripts go to the model that writes
  the brief (minus any chats you [left out](#choose-which-chats-go-in-the-brief)). That includes other
  people's messages in your groups. By default that's Anthropic, through
  your own Claude subscription.
- **To keep everything on your computer**, use a local model: `willy engine use ollama` (or `lmstudio`,
  `llamacpp`). willy then refuses to send messages anywhere else. See [choosing who writes the brief](docs/engines.md).
- Whichever model you use, it gets no tools, so text inside a message can't make it do anything.
- willy then checks the brief itself. Any link that wasn't really shared in your chats is removed, so a
  message can't slip a fake link into your brief. Messages that look like attempts to instruct the AI
  ("ignore previous instructions") are listed under **Heads-up** at the end, so you know someone tried.
- The brief goes only where you send it. Email and Notion copies live in those services.
- Email passwords and Notion tokens are kept in the macOS Keychain or the Linux Secret Service
  (`secret-tool`), never in willy's config file.

## How it works

<p align="center">
  <img src="assets/how-it-works.svg" width="880" alt="Your phone stays linked to wacli, which copies WhatsApp to a private store on your computer all day. Every morning at 6 AM willy reads the last 24 hours from that store, read-only, grouped by Community, group, 1:1 chat and Channel, and turns voice notes into text on your computer with whisper.cpp. An AI model with no tools (Claude by default, or one on your own computer) writes the brief, and willy delivers it as Markdown, HTML, email, Obsidian or Notion. willy never sends anything.">
</p>

## Good to know

- **Channels.** wacli lists the Channels you follow, but it doesn't yet promise to sync their posts. If a
  Channel shows no posts, that's why.
- **Your computer has to be on.** Messages are copied while your computer is awake and signed in. If it was
  asleep, the morning brief can run before the copy has caught up: run `willy run --now` a few minutes
  later for a complete one, or `--hours 48` to catch up on more.
- **Your phone keeps its notifications.** The background sync tells WhatsApp it's a quiet device, so your
  phone keeps buzzing for new messages as usual.
- **Your phone has to check in.** WhatsApp signs out linked devices if your phone is offline for too long.
  If that happens, `willy doctor` says so, and `wacli auth` links again.
- **It only reads.** There's no code in willy that sends, reacts, marks as read or joins anything, and a
  test checks that the scheduled jobs never send.
- **It doesn't hammer WhatsApp.** One quiet connection stays open, like WhatsApp Desktop, and the daily
  brief only reads the copy on your computer. See
  [how often willy talks to WhatsApp](docs/how-willy-talks-to-whatsapp.md).

## Upgrade

1. **The program.** With Homebrew: `brew update && brew upgrade willy wacli`. With mise: `mise upgrade`.
   Otherwise, run `/willy:willy-setup` again: it finds the old version and offers the new one.
2. **The Claude Code skills.** In a terminal:
   ```sh
   claude plugin marketplace update willy
   claude plugin update willy@willy
   ```
   Then restart Claude Code.
3. **Check it.** `willy version` shows the new version and `willy doctor` checks everything. Your settings
   and the background jobs carry over. If you installed willy somewhere new, run `willy schedule install`
   so the jobs use it.

New features are off until you choose them: an upgrade never changes who writes your brief. The
[changelog](CHANGELOG.md) lists what's new.

## Uninstall

```sh
willy schedule uninstall                                  # stop the background jobs
wacli auth logout                                         # or remove "wacli" under Linked devices on your phone
rm -rf ~/.config/willy ~/.local/share/willy               # settings and the voice model
```

Your briefs stay in `~/Documents/willy` until you delete them. Delete wacli's store (see
[Where things live](#where-things-live)) to remove the WhatsApp copy.

## Contributing

Issues and pull requests are welcome. Never include real messages, names, phone numbers or screenshots:
test data is made up. Before a pull request, run:

```sh
go vet ./... && go test ./... && golangci-lint run
```

CI also runs shellcheck, actionlint and a link check. See [AGENTS.md](AGENTS.md) for the rules.

## Credits

Built on [wacli](https://github.com/openclaw/wacli) and [whatsmeow](https://github.com/tulir/whatsmeow),
[whisper.cpp](https://github.com/ggml-org/whisper.cpp) and [Claude Code](https://code.claude.com/docs).
willy is not affiliated with WhatsApp or Meta.

## License

[MIT](LICENSE)
