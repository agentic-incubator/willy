# willy

[![CI](https://github.com/agentic-incubator/willy/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/agentic-incubator/willy/actions/workflows/ci.yml)
[![Go 1.26+](https://img.shields.io/badge/go-1.26%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**A daily brief of your WhatsApp, written by Claude.** Every morning willy reads the last 24 hours of your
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
- **Communities** with their Announcements and groups, then other **groups**, **1:1 chats** and **Channels**.
- **Voice notes** transcribed on your computer (whisper.cpp). Audio never leaves it.
- **Links shared**, deduplicated, with who shared them where.
- Delivered as a **Markdown** file (default), a styled **HTML** page, an **email** to yourself,
  an **Obsidian** note, or a **Notion** page. Pick any mix.
- At **6:00 AM** your time by default. If your computer was asleep, it catches up when it wakes.

## Install

You need a Mac (macOS 15 or newer) or Linux, the WhatsApp app on your phone, and
[Claude Code](https://code.claude.com/docs) signed in with your Claude subscription. Windows support is in
progress.

The easy way is to let Claude do it. In Claude Code:

```text
/plugin marketplace add agentic-incubator/willy
/plugin install willy@willy
/willy-setup
```

`/willy-setup` checks what's already on your computer, installs only what's missing (asking first), links
WhatsApp with a QR code, asks how you want your brief, schedules it, and does a test run.

Prefer the terminal? With [Homebrew](https://brew.sh):

```sh
brew install agentic-incubator/tap/willy   # also installs wacli, ffmpeg and whisper.cpp
```

then run `/willy-setup` in Claude Code, or do it by hand:

```sh
wacli auth                         # scan the QR code: WhatsApp > Settings > Linked devices > Link a device
willy model download               # voice-note transcription model (about 150 MB)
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
| `willy config show` | See your settings; change them with `willy config set` or `/willy-config` |
| `willy schedule uninstall` | Stop the background jobs |

## Privacy

- Your messages are copied to a database on your computer (wacli's store, owner-only permissions).
- Each morning, the last 24 hours of message text and voice-note transcripts go to Anthropic through your
  own Claude subscription, to write the brief. That includes other people's messages in your groups.
  Claude runs with no tools, so text inside a message can't make it do anything.
- The brief goes only where you send it. Email and Notion copies live in those services.
- Email passwords and Notion tokens are kept in your OS keychain, never in willy's config file.

## How it works

<p align="center">
  <img src="assets/how-it-works.svg" width="880" alt="Your phone stays linked to wacli, which copies WhatsApp to a private store on your computer all day. Every morning at 6 AM willy reads the last 24 hours from that store, read-only, grouped by Community, group, 1:1 chat and Channel, and turns voice notes into text on your computer with whisper.cpp. Claude, with no tools, writes the brief, and willy delivers it as Markdown, HTML, email, Obsidian or Notion. willy never sends anything.">
</p>

## Credits

Built on [wacli](https://github.com/openclaw/wacli) and [whatsmeow](https://github.com/tulir/whatsmeow),
[whisper.cpp](https://github.com/ggml-org/whisper.cpp) and [Claude Code](https://code.claude.com/docs).
willy is not affiliated with WhatsApp or Meta.

## License

[MIT](LICENSE)
