package notify_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"app/internal/notify"
	"app/internal/notify/smtp"
	"app/internal/notify/telegram"
)

func TestRenderBothLanguages(t *testing.T) {
	a := notify.Alert{Event: notify.EventHealFailed, Severity: "critical", Server: "web-1", Service: "nginx",
		What: "nginx is down", Action: "restart attempt 3 of 3", IncidentURL: "https://hub/incidents/7", At: time.Unix(0, 0)}
	subj, body := notify.Render(a, "en")
	if !strings.Contains(subj, "CRITICAL") || !strings.Contains(subj, "web-1 / nginx") || !strings.Contains(body, "https://hub/incidents/7") {
		t.Fatalf("english render wrong:\n%s\n%s", subj, body)
	}
	_, body = notify.Render(a, "ar")
	if !strings.Contains(body, "فشل الإصلاح التلقائي") || !strings.Contains(body, "حرج") {
		t.Fatalf("arabic render wrong:\n%s", body)
	}
}

type fakeSMTP struct {
	mu   sync.Mutex
	data []string
	rcpt []string
	auth []string
}

func (f *fakeSMTP) serve(t *testing.T, ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			r := bufio.NewReader(conn)
			w := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
			w("220 fake ESMTP")
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				line = strings.TrimRight(line, "\r\n")
				cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
				switch cmd {
				case "EHLO", "HELO":
					w("250-fake")
					w("250 AUTH PLAIN")
				case "AUTH":
					f.mu.Lock()
					f.auth = append(f.auth, line)
					f.mu.Unlock()
					w("235 ok")
				case "MAIL":
					w("250 ok")
				case "RCPT":
					f.mu.Lock()
					f.rcpt = append(f.rcpt, line)
					f.mu.Unlock()
					w("250 ok")
				case "DATA":
					w("354 go")
					var sb strings.Builder
					for {
						l, err := r.ReadString('\n')
						if err != nil {
							return
						}
						if l == ".\r\n" {
							break
						}
						sb.WriteString(l)
					}
					f.mu.Lock()
					f.data = append(f.data, sb.String())
					f.mu.Unlock()
					w("250 queued")
				case "QUIT":
					w("221 bye")
					return
				default:
					w("250 ok")
				}
			}
		}()
	}
}

func TestSMTPSendsOneMessagePerRecipient(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	srv := &fakeSMTP{}
	go srv.serve(t, ln)

	port, _ := strconv.Atoi(strings.Split(ln.Addr().String(), ":")[1])
	cfg := smtp.Config{Host: "127.0.0.1", Port: port, Encryption: smtp.EncryptionNone, Username: "u", Password: "p",
		From: "alerts@example.com", FromName: "Mendwatch", Recipients: []string{"a@example.com", "b@example.com"}}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	subj, body := notify.Render(notify.Alert{Event: notify.EventOpened, Severity: "warning", Server: "s1"}, "ar")
	sender := smtp.New(cfg)
	for _, r := range cfg.Recipients {
		if err := sender.Send(context.Background(), notify.Message{Recipient: r, Subject: subj, Text: body}); err != nil {
			t.Fatal(err)
		}
	}

	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.data) != 2 || len(srv.rcpt) != 2 || len(srv.auth) != 2 {
		t.Fatalf("expected 2 messages, got data=%d rcpt=%d auth=%d", len(srv.data), len(srv.rcpt), len(srv.auth))
	}
	if strings.Contains(srv.data[0], "b@example.com") {
		t.Fatal("first message exposes the second recipient")
	}
	parts := strings.SplitN(srv.data[0], "\r\n\r\n", 2)
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(parts[1], "\r\n", ""))
	if err != nil || !strings.Contains(string(decoded), "تم رصد مشكلة") {
		t.Fatalf("body not utf-8 base64: %v %q", err, decoded)
	}
}

func TestSMTPConfigValidation(t *testing.T) {
	bad := smtp.Config{Host: "h", Port: 25, Encryption: "ssl", From: "x@y.z", Recipients: []string{"a@b.c"}}
	if bad.Validate() == nil {
		t.Fatal("unknown encryption accepted")
	}
	bad.Encryption = smtp.EncryptionTLS
	bad.Recipients = []string{"not an email"}
	if bad.Validate() == nil {
		t.Fatal("bad recipient accepted")
	}
	implicitOn587 := smtp.Config{Host: "h", Port: 587, Encryption: smtp.EncryptionTLS, From: "x@y.z", Recipients: []string{"a@b.c"}}
	if implicitOn587.Validate() == nil {
		t.Fatal("implicit TLS on port 587 accepted")
	}
}

func TestTelegramSendAndDetect(t *testing.T) {
	const token = "123456789:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	var sent map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bot" + token + "/sendMessage":
			_ = json.NewDecoder(r.Body).Decode(&sent)
			_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
		case "/bot" + token + "/getUpdates":
			_, _ = io.WriteString(w, `{"ok":true,"result":[{"message":{"chat":{"id":-1001,"type":"group","title":"Ops"}}},{"message":{"chat":{"id":-1001,"type":"group","title":"Ops"}}},{"message":{"chat":{"id":42,"type":"private","first_name":"Ali"}}}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"ok":false,"description":"Not Found"}`)
		}
	}))
	defer ts.Close()

	client := &telegram.Client{API: ts.URL, HTTP: ts.Client()}
	cfg := telegram.Config{BotToken: token, ChatID: "-1001"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := client.New(cfg).Send(context.Background(), notify.Message{Subject: "s", Text: "b"}); err != nil {
		t.Fatal(err)
	}
	if sent["chat_id"] != "-1001" || sent["text"] != "s\n\nb" {
		t.Fatalf("unexpected payload %v", sent)
	}
	chats, err := client.DetectChats(context.Background(), token)
	if err != nil || len(chats) != 2 || chats[1].Title != "Ali" {
		t.Fatalf("detect chats: %v %+v", err, chats)
	}
	bad := client.New(telegram.Config{BotToken: "999999999:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB", ChatID: "1"})
	if err := bad.Send(context.Background(), notify.Message{}); err == nil || strings.Contains(err.Error(), "BBBB") {
		t.Fatalf("expected an error without the token, got %v", err)
	}
}
