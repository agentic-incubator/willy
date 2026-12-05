# How often willy talks to WhatsApp

People reasonably ask: if willy writes a brief every day, is it hitting WhatsApp all the time, and could
that look like a bot? The short answer is that the morning brief doesn't contact WhatsApp at all.

## What actually talks to WhatsApp

**One connection, open all day.** A background job runs `wacli sync --follow`. It's a single linked
device, just like WhatsApp Desktop or WhatsApp Web left open on a computer. WhatsApp pushes new messages to
it as they arrive. It never asks "anything new?" on a timer, so there's nothing to poll and nothing to
hammer.

**The morning brief only reads your computer.** At 6 AM (or the time you choose) willy runs wacli with
`--read-only`. In that mode wacli reads the copy of your messages on your computer and refuses to connect
to WhatsApp. Running the brief once a day or ten times a day makes no difference to WhatsApp.

**Voice notes are the only extra traffic.** For each voice note in the brief's window, willy downloads the
audio once so it can turn it into text on your computer. A day with 5 voice notes means 5 downloads,
the same fetch your phone makes when you play one. willy doesn't ask your phone to resend audio that's
missing.

| What | How often | Talks to WhatsApp? |
|---|---|---|
| Background sync (`wacli sync --follow`) | Always on while your computer is awake | Yes: one linked-device connection, like WhatsApp Desktop |
| The daily brief (`willy run`) | Once a day | No: reads the copy on your computer |
| Voice notes | Once per voice note in the window | One download each |
| `willy doctor`, `willy collect` | When you run them | No |

## What keeps it from looking like a bot

- **It never writes.** willy never sends, reacts, marks as read, joins, leaves or changes anything.
  Automated sending is what spam detection looks for.
- **It stays quiet.** The sync uses `--presence-mode quiet`, so it doesn't tell WhatsApp you're online,
  and your phone keeps getting notifications as usual.
- **It doesn't retry in a loop.** If the connection drops, the background job waits 60 seconds before
  starting again, on macOS, Linux and Windows. The WhatsApp library underneath,
  [whatsmeow](https://github.com/tulir/whatsmeow), also waits between reconnect attempts.
- **It doesn't dig through history.** willy never asks WhatsApp for older messages in the background. It
  works with what arrives.

## The risk that remains

WhatsApp has no official way for personal accounts to connect tools like this. Any unofficial linked device
can be flagged, even one that only reads. Reading quietly through one connection keeps that risk as low as
it can be, but not at zero. If WhatsApp ever signs the device out, `willy doctor` says so, and `wacli auth`
links it again.
