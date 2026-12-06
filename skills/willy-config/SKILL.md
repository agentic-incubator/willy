---
name: willy-config
description: Change willy's daily WhatsApp brief settings, such as delivery format, time, folder, which chats to leave out, email, Obsidian vault, Notion page, or which model writes the brief (Claude, a local model, another provider). Use when the user says "change my brief time", "send the brief by email", "add Notion", "use a local model", "use Ollama", or runs /willy-config.
---

# Change willy's settings

Show the current settings with `willy config show`, then change only what the user asks for, one
`willy config set <key> <value>` at a time. Confirm each change in one plain sentence.

| They want | Run |
|---|---|
| A different time | `willy config set brief.time 07:30`, then `willy schedule install` so the job moves |
| Formats | `willy config set brief.formats markdown,email` (markdown, html, email, obsidian, notion) |
| A different folder | `willy config set brief.output_dir ~/Documents/willy` |
| Email | `willy config email gmail` (or icloud, outlook, fastmail), `willy config set email.to <their address>`, then have them run `willy secret set email-password` in their own terminal. For Gmail and iCloud this is an app password, not their normal one: send them to their provider's app-password page. |
| Obsidian | `willy config set obsidian.vault <vault path>` and optionally `obsidian.folder` |
| Notion | They create an internal integration at https://www.notion.so/profile/integrations, share the parent page with it, then `willy config set notion.parent_page <page link>` and run `willy secret set notion-token` in their own terminal |
| Names to watch for | `willy config set brief.my_names "Sam, Samantha"` |
| Leave chats out, or read only some | `willy config set brief.exclude_chats "*padel*, Old Reunion"` or `brief.include_chats "Family, Work*"` (names ignore capitals; `*` is any text; exclude wins). Archived or muted chats: `brief.skip_archived true`, `brief.skip_muted true`. Check the result with `willy collect`. |
| How many tokens it uses | `willy usage` (today, this week, this month, this year, all time), or `willy usage --by day\|week\|month\|year`. Turn the log off with `willy config set usage.track false`. On a Claude subscription tokens count toward plan limits, not a bill. |
| Voice notes off or on | `willy config set voice.enabled false` |
| Who writes the brief | `willy engine list`, then `willy engine use <preset> [model]`. Local and private: `ollama`, `lmstudio`, `llamacpp`. Cloud: `openai`, `xai`, `gemini`, `anthropic`, `openrouter`, each with `willy secret set <preset>-api-key` run in their own terminal. Back to Claude: `willy engine use claude-code`. Always run `willy engine test` after, and say where messages will go (`willy engine show`). Guide: docs/engines.md |
| A bigger local context window | `willy config set engine.context_tokens 16384` (match what the server allows) |
| Better transcription | `willy model download small` (multilingual) or `small.en` |

Never ask the user to paste a password or token into the chat. After changes, run `willy doctor`.
