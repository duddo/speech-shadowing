// Package email sends the app's emails: plain text over SMTP, encrypted
// with STARTTLS or TLS (06.05, D145, D159).
package email

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/duddo/speech-shadowing/internal/settings"
)

// SiteName is the From display name and the first line of the footer
// (06.05).
const SiteName = "Speech Shadowing"

// Message is an email to send. Body is plain text, without the footer.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Server is the SMTP server and what the email needs from the settings.
type Server struct {
	settings.SMTP
	PublicURL string        // in the footer; its host names us to the server
	Timeout   time.Duration // for the whole exchange (D118)
}

// testRoots replaces the system's certificate authorities in tests.
var testRoots *x509.CertPool

// Send sends msg. Errors say which step failed, e.g. "authentication: ...",
// and may contain the server's reply, which may contain email addresses:
// log them with Redact.
func Send(ctx context.Context, srv Server, msg Message) error {
	ctx, cancel := context.WithTimeout(ctx, srv.Timeout)
	defer cancel()
	addr := net.JoinHostPort(srv.Host, strconv.Itoa(srv.Port))
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("connection: %w", err)
	}
	defer conn.Close()
	// The timeout covers every step, not only the connection.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	tlsConfig := &tls.Config{ServerName: srv.Host, RootCAs: testRoots, MinVersion: tls.VersionTLS12}
	if srv.Security == settings.SecurityTLS {
		tc := tls.Client(conn, tlsConfig)
		if err := tc.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("TLS: %w", err)
		}
		conn = tc
	}
	c, err := smtp.NewClient(conn, srv.Host)
	if err != nil {
		return fmt.Errorf("greeting: %w", err)
	}
	if err := c.Hello(helloName(srv.PublicURL)); err != nil {
		return fmt.Errorf("greeting: %w", err)
	}
	if srv.Security == settings.SecuritySTARTTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("STARTTLS: the server doesn't offer it")
		}
		if err := c.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if srv.User != "" {
		if err := c.Auth(smtp.PlainAuth("", srv.User, srv.Password, srv.Host)); err != nil {
			return fmt.Errorf("authentication: %w", err)
		}
	}
	if err := c.Mail(srv.Sender); err != nil {
		return fmt.Errorf("sender: %w", err)
	}
	if err := c.Rcpt(msg.To); err != nil {
		return fmt.Errorf("recipient: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("message: %w", err)
	}
	if _, err := w.Write(compose(srv.Sender, srv.PublicURL, msg, time.Now())); err != nil {
		return fmt.Errorf("message: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("message: %w", err)
	}
	if err := c.Quit(); err != nil {
		return fmt.Errorf("quit: %w", err)
	}
	return nil
}

// helloName is the name we greet the server with: the public URL's host,
// or "localhost" without one.
func helloName(publicURL string) string {
	if u, err := url.Parse(publicURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return "localhost"
}

// compose writes the message as sent: headers, then the body and the footer
// in quoted-printable UTF-8 (06.05).
func compose(sender, publicURL string, msg Message, now time.Time) []byte {
	var b bytes.Buffer
	header := func(name, value string) {
		b.WriteString(name)
		b.WriteString(": ")
		b.WriteString(value)
		b.WriteString("\r\n")
	}
	header("From", (&mail.Address{Name: SiteName, Address: sender}).String())
	header("To", (&mail.Address{Address: msg.To}).String())
	header("Subject", mime.QEncoding.Encode("utf-8", msg.Subject))
	header("Date", now.Format(time.RFC1123Z))
	_, domain, _ := strings.Cut(sender, "@")
	header("Message-ID", "<"+strings.ToLower(rand.Text())+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	// No automatic replies, e.g. out of office, to the sender (06.05).
	header("Auto-Submitted", "auto-generated")
	b.WriteString("\r\n")

	// The footer: the site name and the public URL (06.05), after the
	// usual signature separator.
	body := strings.TrimRight(msg.Body, "\n") + "\n\n-- \n" + SiteName + "\n"
	if publicURL != "" {
		body += publicURL + "\n"
	}
	qp := quotedprintable.NewWriter(&b)
	qp.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	qp.Close()
	return b.Bytes()
}

// address matches an email address in text. The local part may hold an
// apostrophe, as in o'brien@example.org (D190); the domain can't.
var address = regexp.MustCompile(`[^\s<>@":,;]+@[^\s<>@"':,;]+`)

// Redact hides the email addresses in s, e.g. a server's reply, so it can
// be logged (D93).
func Redact(s string) string {
	return address.ReplaceAllString(s, "<email>")
}
