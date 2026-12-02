package deliver

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/config"
	"github.com/agentic-incubator/willy/internal/render"
	"github.com/agentic-incubator/willy/internal/secret"
)

// sendEmail sends the brief to the user's own address as HTML with a plain-text alternative.
// It refuses to send anywhere but email.to, which setup fills with the user's own address.
func sendEmail(ctx context.Context, e config.Email, b Brief) (string, error) {
	if e.To == "" || e.SMTPHost == "" {
		return "", fmt.Errorf("email.to and email.smtp_host must be set (run `willy config email`)")
	}
	from := e.From
	if from == "" {
		from = e.To
	}
	user := e.Username
	if user == "" {
		user = from
	}
	pass, err := secret.Get(secret.EmailPassword)
	if err != nil {
		return "", err
	}
	msg, err := buildEmail(from, e.To, b)
	if err != nil {
		return "", err
	}
	port := e.SMTPPort
	if port == 0 {
		port = 587
	}
	addr := net.JoinHostPort(e.SMTPHost, strconv.Itoa(port))
	auth := smtp.PlainAuth("", user, pass, e.SMTPHost)

	done := make(chan error, 1)
	go func() {
		if port == 465 {
			done <- sendImplicitTLS(addr, e.SMTPHost, auth, from, e.To, msg)
			return
		}
		done <- smtp.SendMail(addr, auth, from, []string{e.To}, msg) // STARTTLS when offered
	}()
	select {
	case err := <-done:
		return e.To, err
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(2 * time.Minute):
		return "", fmt.Errorf("email: timed out talking to %s", addr)
	}
}

func buildEmail(from, to string, b Brief) ([]byte, error) {
	page, err := render.Page(b.Markdown)
	if err != nil {
		return nil, err
	}
	boundary := randomHex(12)
	var buf bytes.Buffer
	h := func(k, v string) { buf.WriteString(k + ": " + v + "\r\n") }
	h("From", from)
	h("To", to)
	h("Subject", render.Title(b.Markdown))
	h("Date", time.Now().Format(time.RFC1123Z))
	h("Message-ID", "<"+randomHex(16)+"@willy.local>")
	h("MIME-Version", "1.0")
	h("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	buf.WriteString("\r\n")
	part := func(ctype, body string) error {
		buf.WriteString("--" + boundary + "\r\n")
		buf.WriteString("Content-Type: " + ctype + "; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		w := quotedprintable.NewWriter(&buf)
		if _, err := w.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n"))); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		buf.WriteString("\r\n")
		return nil
	}
	if err := part("text/plain", b.Markdown); err != nil {
		return nil, err
	}
	if err := part("text/html", page); err != nil {
		return nil, err
	}
	buf.WriteString("--" + boundary + "--\r\n")
	return buf.Bytes(), nil
}

func sendImplicitTLS(addr, host string, auth smtp.Auth, from, to string, msg []byte) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Auth(auth); err != nil {
		return err
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
