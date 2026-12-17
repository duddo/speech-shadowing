package email

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/duddo/speech-shadowing/internal/settings"
)

func TestCompose(t *testing.T) {
	msg := Message{To: "admin@example.org", Subject: "Email di prova è qui", Body: "Le impostazioni funzionano.\n"}
	raw := compose("no-reply@example.org", "https://shadowing.example.org", msg, time.Now())
	if strings.Contains(strings.ReplaceAll(string(raw), "\r\n", ""), "\n") {
		t.Error("a line ends with a bare LF, want CRLF")
	}
	m, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"From":           `"Speech Shadowing" <no-reply@example.org>`,
		"To":             "<admin@example.org>",
		"Content-Type":   "text/plain; charset=utf-8",
		"Auto-Submitted": "auto-generated",
	} {
		if got := m.Header.Get(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	var dec mime.WordDecoder
	if subject, _ := dec.DecodeHeader(m.Header.Get("Subject")); subject != msg.Subject {
		t.Errorf("Subject decodes to %q, want %q", subject, msg.Subject)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	if err != nil {
		t.Fatal(err)
	}
	want := "Le impostazioni funzionano.\r\n\r\n-- \r\nSpeech Shadowing\r\nhttps://shadowing.example.org\r\n"
	if string(body) != want {
		t.Errorf("body %q, want %q", body, want)
	}
}

func TestRedact(t *testing.T) {
	in := "recipient: 550 5.1.1 <someone@example.org>: Recipient address rejected"
	want := "recipient: 550 5.1.1 <<email>>: Recipient address rejected"
	if got := Redact(in); got != want {
		t.Errorf("Redact = %q, want %q", got, want)
	}
	// D190: an apostrophe in the local part.
	if got := Redact("<o'brien@example.org> rejected"); got != "<<email>> rejected" {
		t.Errorf("Redact = %q", got)
	}
}

func TestSend(t *testing.T) {
	for _, tt := range []struct {
		security string
		starttls bool // the server offers STARTTLS
		wantErr  string
	}{
		{settings.SecuritySTARTTLS, true, ""},
		{settings.SecurityTLS, false, ""},
		{settings.SecuritySTARTTLS, false, "STARTTLS: the server doesn't offer it"},
	} {
		srv := startFakeSMTP(t, tt.security == settings.SecurityTLS, tt.starttls)
		err := Send(context.Background(), Server{
			SMTP: settings.SMTP{Host: "127.0.0.1", Port: srv.port, Security: tt.security,
				User: "user", Password: "secret", Sender: "no-reply@example.org"},
			PublicURL: "https://shadowing.example.org",
			Timeout:   5 * time.Second,
		}, Message{To: "admin@example.org", Subject: "Test", Body: "It works."})
		if tt.wantErr != "" {
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("%s, no STARTTLS offered: err %v, want %q", tt.security, err, tt.wantErr)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", tt.security, err)
		}
		got := <-srv.received
		if got.hello != "EHLO shadowing.example.org" || !got.authenticated ||
			got.rcpt != "RCPT TO:<admin@example.org>" || !strings.Contains(got.data, "Auto-Submitted: auto-generated") {
			t.Errorf("%s: the server got %+v", tt.security, got)
		}
	}
}

// fakeSMTP is an SMTP server for one message, with a self-signed
// certificate that Send trusts.
type fakeSMTP struct {
	port     int
	received chan received
}

type received struct {
	hello         string
	authenticated bool
	rcpt, data    string
}

func startFakeSMTP(t *testing.T, implicitTLS, offerSTARTTLS bool) *fakeSMTP {
	t.Helper()
	cert, roots := selfSigned(t)
	testRoots = roots
	t.Cleanup(func() { testRoots = nil })
	config := &tls.Config{Certificates: []tls.Certificate{cert}}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeSMTP{port: ln.Addr().(*net.TCPAddr).Port, received: make(chan received, 1)}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		encrypted := implicitTLS
		if implicitTLS {
			conn = tls.Server(conn, config)
		}
		r := bufio.NewReader(conn)
		reply := func(s string) {
			io.WriteString(conn, s)
			io.WriteString(conn, "\r\n")
		}
		var got received
		reply("220 fake ESMTP")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			verb, _, _ := strings.Cut(line, " ")
			switch strings.ToUpper(verb) {
			case "EHLO":
				got.hello = line
				switch {
				case encrypted:
					reply("250-fake\r\n250 AUTH PLAIN")
				case offerSTARTTLS:
					reply("250-fake\r\n250 STARTTLS")
				default:
					reply("250 fake")
				}
			case "STARTTLS":
				reply("220 go ahead")
				conn = tls.Server(conn, config)
				r = bufio.NewReader(conn)
				encrypted = true
			case "AUTH":
				got.authenticated = encrypted
				reply("235 ok")
			case "MAIL":
				reply("250 ok")
			case "RCPT":
				got.rcpt = line
				reply("250 ok")
			case "DATA":
				reply("354 go ahead")
				var data strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					data.WriteString(l)
				}
				got.data = data.String()
				reply("250 queued")
			case "QUIT":
				reply("221 bye")
				f.received <- got
				return
			default:
				reply("502 not implemented")
			}
		}
	}()
	return f
}

// selfSigned returns a certificate for 127.0.0.1 and a pool that trusts it.
func selfSigned(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "fake smtp"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, roots
}
