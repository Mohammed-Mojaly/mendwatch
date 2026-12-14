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

	"app/internal/notify"
	"app/internal/notify/smtp"
	"app/internal/notify/telegram"
)

func TestDefaultTemplatesRenderEveryEvent(t *testing.T) {
	tpl := notify.DefaultTemplates()
	if err := tpl.Validate(); err != nil {
		t.Fatal(err)
	}
	a := notify.SampleAlert(notify.EventHealFailed)
	a.Server = "web-1 <b>"
	r, err := tpl.Render(a)
	if err != nil {
		t.Fatal(err)
	}
	if r.Subject != "[CRITICAL] Automatic repair failed: web-1 <b> / nginx" {
		t.Fatalf("subject %q", r.Subject)
	}
	if !strings.Contains(r.Text, "Reason:") || !strings.Contains(r.Text, a.IncidentURL) {
		t.Fatalf("text:\n%s", r.Text)
	}
	if !strings.Contains(r.HTML, "web-1 &lt;b&gt;") || strings.Contains(r.HTML, "web-1 <b>") {
		t.Fatal("HTML template does not escape values")
	}
	if !strings.Contains(r.HTML, `href="https://mendwatch.example.com/incidents/42"`) {
		t.Fatal("HTML has no incident link")
	}
}

func TestCustomTemplatesInAnyLanguage(t *testing.T) {
	custom := notify.Templates{
		Titles:  map[string]string{notify.EventOpened: "تم رصد مشكلة"},
		Subject: `{{.Title}} - {{.Server}}`,
		Text:    `{{.Title}}{{"\n"}}الخادم: {{.Server}}{{if eq .Severity "critical"}} (حرج){{end}}`,
	}
	if err := custom.Validate(); err != nil {
		t.Fatal(err)
	}
	r := custom.MustRender(notify.SampleAlert(notify.EventOpened))
	if r.Subject != "تم رصد مشكلة - web-01" || r.Text != "تم رصد مشكلة\nالخادم: web-01 (حرج)\n" {
		t.Fatalf("custom render: %q %q", r.Subject, r.Text)
	}
	if !strings.Contains(r.HTML, "تم رصد مشكلة") {
		t.Fatal("empty HTML should fall back to the default layout with the custom title")
	}
}

func TestBrokenTemplatesAreRefusedAndNeverBlockAlerts(t *testing.T) {
	for _, bad := range []notify.Templates{
		{Subject: "{{.Title"},
		{Text: "{{.Nope}}"},
		{HTML: "{{range}}"},
		{Subject: strings.Repeat("x", notify.MaxSubject+1)},
	} {
		if bad.Validate() == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	r := notify.Templates{Text: "{{.Nope}}"}.MustRender(notify.SampleAlert(notify.EventResolved))
	if !strings.HasPrefix(r.Text, "✅ [WARNING] Resolved") {
		t.Fatalf("no fallback to defaults: %q", r.Text)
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
	sender := smtp.New(cfg)
	for _, r := range cfg.Recipients {
		if err := sender.Send(context.Background(), notify.Message{Recipient: r, Subject: "تم رصد مشكلة", Text: "تم رصد مشكلة على s1"}); err != nil {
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
	if sent["chat_id"] != "-1001" || sent["text"] != "b" {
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

func TestTelegramTemplateShowsWhatKindOfAlertItIs(t *testing.T) {
	tpl := notify.DefaultTemplates()
	a := notify.SampleAlert(notify.EventOpened)
	a.What = "disk <90%> & rising"
	r, err := tpl.Render(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"🔴 <b>Problem detected</b>", "<b>web-01</b> › nginx", "#critical",
		"disk &lt;90%&gt; &amp; rising", `<a href="https://mendwatch.example.com/incidents/42">`} {
		if !strings.Contains(r.Telegram, want) {
			t.Fatalf("telegram body lacks %q:\n%s", want, r.Telegram)
		}
	}
	for ev, icon := range map[string]string{notify.EventResolved: "✅", notify.EventHealSucceeded: "🛠️", notify.EventHealFailed: "🚨"} {
		r := tpl.MustRender(notify.SampleAlert(ev))
		if !strings.HasPrefix(r.Telegram, icon) {
			t.Fatalf("%s starts %q", ev, r.Telegram)
		}
	}
}

func TestTelegramSendsHTMLAndFallsBackToText(t *testing.T) {
	const token = "123456789:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	var mu sync.Mutex
	var sent []map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p map[string]any
		_ = json.NewDecoder(r.Body).Decode(&p)
		mu.Lock()
		sent = append(sent, p)
		mu.Unlock()
		if p["parse_mode"] == "HTML" && strings.Contains(p["text"].(string), "<blink>") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"ok":false,"description":"Bad Request: can't parse entities: Unsupported start tag \"blink\""}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
	}))
	defer ts.Close()
	sender := (&telegram.Client{API: ts.URL, HTTP: ts.Client()}).New(telegram.Config{BotToken: token, ChatID: "1"})

	if err := sender.Send(context.Background(), notify.Message{Text: "plain", HTML: "<b>rich</b>"}); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0]["parse_mode"] != "HTML" || sent[0]["text"] != "<b>rich</b>" {
		t.Fatalf("rich send: %v", sent)
	}
	sent = nil
	if err := sender.Send(context.Background(), notify.Message{Text: "plain", HTML: "<blink>x</blink>"}); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent[1]["parse_mode"] != nil || sent[1]["text"] != "plain" {
		t.Fatalf("fallback: %v", sent)
	}
}
