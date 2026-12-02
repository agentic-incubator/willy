// Package voice transcribes WhatsApp voice notes on this machine with ffmpeg and whisper.cpp.
// Audio never leaves the computer.
package voice

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Transcriber turns an audio file into text.
type Transcriber struct {
	FFmpeg   string
	Whisper  string
	Model    string
	Language string // "auto" or a code like "en"
	Timeout  time.Duration
}

// Available reports whether the tools and the model are present, and why not if they aren't.
func (t Transcriber) Available() error {
	for _, bin := range []string{t.FFmpeg, t.Whisper} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("%s not found", bin)
		}
	}
	if _, err := os.Stat(t.Model); err != nil {
		return fmt.Errorf("whisper model not found at %s", t.Model)
	}
	return nil
}

// Transcribe converts audio (WhatsApp sends Opus in .ogg) to 16 kHz mono WAV, then runs whisper.cpp.
func (t Transcriber) Transcribe(ctx context.Context, audio string) (string, error) {
	timeout := t.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dir, err := os.MkdirTemp("", "willy-voice-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	wav := filepath.Join(dir, "note.wav")

	conv := exec.CommandContext(ctx, t.FFmpeg, "-nostdin", "-loglevel", "error", "-y", "-i", audio, "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", wav)
	if out, err := conv.CombinedOutput(); err != nil {
		return "", fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(string(out)))
	}
	lang := t.Language
	if lang == "" {
		lang = "auto"
	}
	w := exec.CommandContext(ctx, t.Whisper, "-m", t.Model, "-f", wav, "-l", lang, "-nt", "-np")
	var stdout, stderr bytes.Buffer
	w.Stdout, w.Stderr = &stdout, &stderr
	if err := w.Run(); err != nil {
		return "", fmt.Errorf("whisper: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.Join(strings.Fields(stdout.String()), " "), nil
}
