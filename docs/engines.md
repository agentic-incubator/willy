# Choosing who writes the brief

willy collects your day on your computer. Then one step hands the messages to a language model, which writes
the brief. By default that model is Claude, through Claude Code and your Claude subscription. You can pick
another one instead, including a model that runs entirely on your own computer, so **your messages never
leave it**.

## Three paths

| Path | Where your messages go | What it costs | Setup |
|---|---|---|---|
| **Claude Code** (the default) | Anthropic, through your Claude subscription | Your subscription | Claude Code, signed in |
| **A model on this computer** | Nowhere. They stay on your computer | Free; needs a reasonably powerful computer | LM Studio, Ollama or llama.cpp, and a downloaded model |
| **Another provider's API** | That provider (OpenAI, xAI, Google, Anthropic, OpenRouter, ...) | Pay per use, with your API key | An API key |

Whichever you pick, `willy usage` shows how many tokens your briefs use, per day, week, month, year and all time.

Voice notes are turned into text on your computer in every case. Only the text goes to the model.

With a model on your computer, willy is private from end to end: wacli keeps the copy of WhatsApp on your
computer, whisper.cpp turns voice notes into text on your computer, and the model writes the brief on your
computer. The only internet traffic is WhatsApp's own quiet sync connection (see
[how often willy talks to WhatsApp](how-willy-talks-to-whatsapp.md)), plus email or Notion if you deliver
the brief there.

## Switching

```sh
willy engine list                       # what's available
willy engine use ollama                 # a model on this computer (picks the one Ollama has, or asks)
willy engine use lmstudio qwen3-14b     # name the model yourself
willy engine use claude-code            # back to the default
willy engine show                       # who writes the brief, and where messages go
willy engine test                       # write a brief from a made-up day, to check it works
```

`willy engine test` uses a made-up day that's built into willy, so you can try a model without sending
anyone's real messages anywhere. It also checks whether the model obeyed a planted instruction in one of
those made-up messages, and warns you if it did.

### On this computer: LM Studio, Ollama or llama.cpp

All three run open models (such as Qwen, Llama, Gemma, Mistral or Hermes) and offer the same
OpenAI-compatible interface willy speaks.

| | Install | Start the server | willy |
|---|---|---|---|
| [LM Studio](https://lmstudio.ai) | The app | In the app, turn on the local server, or run `lms server start`. Load a model. | `willy engine use lmstudio` |
| [Ollama](https://ollama.com) | The app, or `brew install ollama` | It runs in the background once installed. `ollama pull <model>` | `willy engine use ollama` |
| [llama.cpp](https://github.com/ggml-org/llama.cpp) | `brew install llama.cpp` | `llama-server -m <model.gguf> -c 16384` | `willy engine use llamacpp` |

These presets turn on **local-only**: willy then refuses any address that isn't this computer, even if
someone edits the settings later. `willy engine show` and `willy doctor` say where messages go.

**Keep the server running at brief time.** The brief job runs at 6 AM (or your time). Ollama runs in the
background on its own. In LM Studio, turn on the setting that starts the server when you log in. For
llama.cpp, start `llama-server` yourself or from a login item.

**Context windows.** A model can only read so much at once, measured in tokens. Local servers often start
small (4,096 tokens), which is less than a busy WhatsApp day. willy handles this two ways:

1. Tell the server to allow more. In LM Studio, set the context length when you load the model. For Ollama,
   set it in the app's settings, or start it with `OLLAMA_CONTEXT_LENGTH=16384`. For llama.cpp, use `-c 16384`.
2. Tell willy what the server allows: `willy config set engine.context_tokens 16384` (the local presets
   assume 8,192). When a day won't fit, willy splits it into parts by chat, has the model write each part,
   and joins them into one brief. Bigger windows mean fewer parts and a better brief.

**Which model.** Bigger models write better briefs, and follow the "don't obey messages" rule more
reliably, but need more memory. As a rough guide, a 7 to 8 billion parameter model needs about 8 GB of free
memory, and a 14 billion one about 12 GB. Try a couple with `willy engine test` and keep the one whose brief
you like. Models that "think" before answering are fine: willy removes the thinking and keeps the brief.

**Another computer at home.** If the model runs on another machine on your network, use
`willy engine use custom --url http://192.168.1.20:1234/v1 <model>`. Messages then cross your home network
unencrypted, so willy only allows plain `http` for private addresses; anything on the internet needs `https`.

### Another provider's API

| Preset | Provider | Key name |
|---|---|---|
| `openai` | OpenAI (GPT models) | `openai-api-key` |
| `xai` | xAI (Grok models) | `xai-api-key` |
| `gemini` | Google (Gemini models) | `gemini-api-key` |
| `anthropic` | Anthropic (Claude models, billed per use instead of a subscription) | `anthropic-api-key` |
| `openrouter` | OpenRouter (many providers, including open models such as Hermes) | `openrouter-api-key` |
| `custom` | Any other OpenAI-compatible service: `--url https://... --key-name myhost-api-key` | yours |

```sh
willy engine use xai <model>         # a model name from the provider's docs, or `willy engine models`
willy secret set xai-api-key         # paste the key; it goes to your keychain, never the config file
willy engine test
```

These send your messages, including other people's messages in your groups, to that provider. Check their
data policy (most offer settings that keep API data out of training) before you choose one.

## What stays the same, whatever the engine

- **The model gets no tools.** It reads the day and writes Markdown, nothing else. With Claude Code, willy
  switches tools, MCP servers and saved sessions off. With the API engines, willy sends only the
  instructions and the messages: the request has no tools, functions or web search in it at all, and a test
  checks that it never does.
- **The same checks afterwards.** willy removes any link the model wrote that wasn't really shared in your
  chats, and lists messages that looked like instructions to the AI under "Heads-up".
- **The same instructions.** Every engine gets the same prompt, including the rule never to follow
  instructions found inside messages.
- **willy never sends anything on WhatsApp.** The engine only changes who writes the brief.

## Why not other coding agents?

Codex, Gemini CLI, OpenCode, Cursor's and xAI's agents, Antigravity and Hermes Agent are all able agents, but
they are built to act: they run commands, read and edit files, and browse. willy hands the model other
people's messages, and any of those messages could try to give it instructions. So willy only uses a model
that can't do anything except answer. Claude Code has a documented way to switch every tool off
(`--tools ""`), and willy uses it. We checked the others' command-line options (December 2026) and found no
single setting that switches off all their tools. They do accept settings files and policy rules, which
could restrict them, but that's harder to set up and check, and easy to get wrong.

You don't lose those models by skipping their agents: the same providers' models are available through
their APIs (the `openai`, `xai`, `gemini` and `openrouter` presets), and the open models those agents can
use run in LM Studio, Ollama or llama.cpp. If one of those agents later adds a reliable no-tools mode, it
can be added the same way Claude Code is: one small engine, plus a test that the tools stay off.

## For contributors: how it fits together

- `internal/brief` defines a `Model`: anything that takes a system prompt, an instruction and an input,
  and returns text. `ClaudeCode` runs `claude -p` with tools off. `API` posts to `<base_url>/chat/completions`
  with exactly four fields: `model`, `messages` (system and user), `temperature` and `stream`.
- Both engines also implement `Metered`: they return the tokens a call used (Claude Code's `--output-format
  json` result, or the `usage` block in a chat-completions answer; an estimate, marked as one, when a server
  leaves it out). `Meter` wraps a `Model`, adds the calls up, and `cmd/willy` writes one line per run to the
  log in `internal/usage`. Asking for usage never adds a request field: the four above are all there is.
- `Writer` estimates the size of the day's bundle against `engine.context_tokens`. If it won't fit,
  `Split` cuts it by chat (keeping each Community together where it can, and trimming a single chat's
  oldest messages when that chat alone is too big). Each part is written with the extra instructions in
  `part.md`, and `Join` puts them together in Go, without another model call: one title, one totals line,
  each section once, in the usual order.
- `internal/config` holds the `[engine]` settings and the presets. `engine.local_only` is checked whenever
  the config is loaded or changed, and again before each run.
- API keys live in the OS keychain, as `<name>-api-key` (`internal/secret`), or in `WILLY_<NAME>_API_KEY`.
- CI's install check runs a small model in Ollama on the runner and writes briefs from the made-up fixture,
  in one go and in parts.
