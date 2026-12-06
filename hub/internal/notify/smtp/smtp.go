// Package smtp sends alert emails over SMTP with plain Go (no framework mailer,
// which has no SMTP transport). One email per recipient; recipients never see each other.
package smtp

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"app/internal/notify"
)

// Encryption modes.
const (
	EncryptionNone     = "none"
	EncryptionSTARTTLS = "starttls"
	EncryptionTLS      = "tls"
)

// Config is stored encrypted in the channel row.
type Config struct {
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	Encryption string   `json:"encryption"`
	Username   string   `json:"username"`
	Password   string   `json:"password"`
	From       string   `json:"from"`
	FromName   string   `json:"from_name"`
	Recipients []string `json:"recipients"`
	// InsecureSkipVerify is for test servers with self-signed certificates.
	InsecureSkipVerify bool `json:"insecure_skip_verify"`
}

// Validate checks the config before it is saved.
func (c Config) Validate() error {
	if c.Host == "" || c.Port <= 0 || c.Port > 65535 {
		return errors.New("host and port are required")
	}
	switch c.Encryption {
	case EncryptionNone, EncryptionSTARTTLS, EncryptionTLS:
	default:
		return errors.New("encryption must be none, starttls or tls")
	}
	if c.Encryption == EncryptionTLS && c.Port == 587 {
		return errors.New("port 587 uses STARTTLS; choose starttls, or tls with port 465")
	}
	if _, err := mail.ParseAddress(c.From); err != nil {
		return fmt.Errorf("invalid from address: %w", err)
	}
	if len(c.Recipients) == 0 {
		return errors.New("at least one recipient is required")
	}
	for _, r := range c.Recipients {
		if _, err := mail.ParseAddress(r); err != nil {
			return fmt.Errorf("invalid recipient %q", r)
		}
	}
	return nil
}

// RecipientKey identifies an address across channels for deduplication.
func RecipientKey(addr string) string { return "email:" + strings.ToLower(strings.TrimSpace(addr)) }

// Sender sends through one SMTP account.
type Sender struct {
	cfg     Config
	timeout time.Duration
	now     func() time.Time
}

// New returns a sender for cfg.
func New(cfg Config) *Sender { return &Sender{cfg: cfg, timeout: 20 * time.Second, now: time.Now} }

var _ notify.Notifier = (*Sender)(nil)

// Send delivers msg to msg.Recipient.
func (s *Sender) Send(ctx context.Context, msg notify.Message) error {
	if msg.Recipient == "" {
		return errors.New("smtp: no recipient")
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	tlsCfg := &tls.Config{ServerName: s.cfg.Host, InsecureSkipVerify: s.cfg.InsecureSkipVerify, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	var err error
	dialer := &net.Dialer{}
	if s.cfg.Encryption == EncryptionTLS {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp: connect %s: %w", addr, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("smtp: greeting: %w", err)
	}
	defer c.Close()

	if s.cfg.Encryption == EncryptionSTARTTLS {
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("smtp: starttls: %w", err)
		}
	}
	if s.cfg.Username != "" {
		if err := c.Auth(plainAuth{username: s.cfg.Username, password: s.cfg.Password, allowPlain: s.cfg.Encryption != EncryptionNone}); err != nil {
			return fmt.Errorf("smtp: auth: %w", err)
		}
	}
	if err := c.Mail(s.cfg.From); err != nil {
		return fmt.Errorf("smtp: mail from: %w", err)
	}
	if err := c.Rcpt(msg.Recipient); err != nil {
		return fmt.Errorf("smtp: rcpt to: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp: data: %w", err)
	}
	if _, err := w.Write(s.build(msg)); err != nil {
		return fmt.Errorf("smtp: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp: end data: %w", err)
	}
	return c.Quit()
}

func (s *Sender) build(msg notify.Message) []byte {
	from := mail.Address{Name: s.cfg.FromName, Address: s.cfg.From}
	var b bytes.Buffer
	header := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	header("From", from.String())
	header("To", msg.Recipient)
	header("Subject", mime.BEncoding.Encode("utf-8", msg.Subject))
	header("Date", s.now().Format(time.RFC1123Z))
	header("Message-ID", fmt.Sprintf("<%d.%s@mendwatch>", s.now().UnixNano(), strconv.Itoa(len(msg.Recipient))))
	header("MIME-Version", "1.0")
	if msg.HTML == "" {
		header("Content-Type", `text/plain; charset="utf-8"`)
		header("Content-Transfer-Encoding", "base64")
		b.WriteString("\r\n")
		writeBase64(&b, msg.Text)
		return b.Bytes()
	}
	boundary := fmt.Sprintf("mendwatch-%d", s.now().UnixNano())
	header("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")
	for _, part := range []struct{ typ, body string }{{"text/plain", msg.Text}, {"text/html", msg.HTML}} {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=\"utf-8\"\r\nContent-Transfer-Encoding: base64\r\n\r\n", boundary, part.typ)
		writeBase64(&b, part.body)
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}

func writeBase64(b *bytes.Buffer, s string) {
	enc := base64.StdEncoding.EncodeToString([]byte(s))
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
}

// plainAuth is PLAIN auth. The standard library refuses PLAIN without TLS except on
// localhost; we follow that rule unless encryption is explicitly "none" and the user
// accepted it, because local relays (Postfix on 127.0.0.1:25) are common on panel servers.
type plainAuth struct {
	username, password string
	allowPlain         bool
}

func (a plainAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS && !a.allowPlain && !isLocal(server.Name) {
		return "", nil, errors.New("refusing to send password over an unencrypted connection")
	}
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}

func (a plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected server challenge")
	}
	return nil, nil
}

func isLocal(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}
