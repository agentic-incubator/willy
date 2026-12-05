---
name: willy-doctor
description: Check that willy's daily WhatsApp brief is healthy and fix what isn't. Use when the brief didn't arrive, looks empty or stale, or the user says "is willy working", "my brief is missing", or runs /willy-doctor.
---

# Check willy

1. Run `willy doctor`. Every line starting with `FIX` is a problem.
2. Run the detection script (`bash "<plugin root>/scripts/detect.sh"`, two folders above this file) to
   see whether the background jobs are installed.
3. Explain each problem in one plain sentence and fix it with the user's yes:

| Problem | Fix |
|---|---|
| WhatsApp not linked, or session revoked | Re-pair: `wacli auth` (see /willy-setup step 4). This happens if the phone unlinks the device or WhatsApp logs it out. |
| Messages stored is 0, or the last brief was empty | The sync job isn't running: `willy schedule install`. Check the log in `~/Library/Logs/willy/` (macOS) or `journalctl --user -u willy-sync` (Linux). |
| brief engine: "nothing is answering" | The local model server isn't running: open LM Studio and start its server, start Ollama, or start `llama-server`. Then `willy engine test`. |
| brief engine: model not listed | The server doesn't have that model: `willy engine models`, then `willy engine use <preset> <model>` |
| brief engine: API key refused or not set | Have them run `willy secret set <preset>-api-key` in their own terminal |
| "ran out of room" | The local model's context window is too small for the day: lower `engine.context_tokens` (willy then writes in more, smaller parts) or raise the server's context length |
| Claude Code missing or not signed in | Run `claude` once and sign in. For background runs that still fail, `claude setup-token` and set `CLAUDE_CODE_OAUTH_TOKEN`. |
| Voice transcription | `brew install ffmpeg whisper-cpp` (or their own tool manager), then `willy model download` |
| Email or Notion | `/willy-config` |
| Last brief older than a day | Look at the brief job's log, then run `willy run --now` to see the error directly |

4. Finish with `willy doctor` again and report what's fixed.

Never run wacli commands that send or change chats. If the user suspects their WhatsApp account was
restricted, say so plainly and suggest pausing willy (`willy schedule uninstall`) until it's resolved.
