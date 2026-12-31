package notify

import (
	"bytes"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
	"time"
)

// Templates decide what every alert says. Admins can rewrite them (in any
// language); an empty field falls back to its default.
type Templates struct {
	Titles  map[string]string `json:"titles"`
	Subject string            `json:"subject"`
	Text    string            `json:"text"`
	HTML    string            `json:"html"`
	// Telegram is Telegram's HTML subset: <b>, <i>, <u>, <s>, <code>, <pre>, <a href>.
	Telegram string `json:"telegram"`
}

// Rendered is an alert turned into a message body.
type Rendered struct {
	Subject  string `json:"subject"`
	Text     string `json:"text"`
	HTML     string `json:"html"`
	Telegram string `json:"telegram"`
}

// Data is what a template sees.
type Data struct {
	Event    string
	Title    string
	Severity string
	Server   string
	Service  string
	Rule     string
	What     string
	Action   string
	Reason   string
	Top      string
	Findings string
	URL      string
	Time     string
	Color    string
	Icon     string
}

// Variables documents Data for the template editor.
var Variables = []struct{ Name, Description string }{
	{".Title", "The event's title, from the titles above"},
	{".Event", "opened, heal_succeeded, heal_failed, resolved, test or channel_unhealthy"},
	{".Severity", "info, warning or critical"},
	{".Server", "Server name"},
	{".Service", "Service name (may be empty)"},
	{".Rule", "Rule name (may be empty)"},
	{".What", "What happened, e.g. \"nginx is down\""},
	{".Action", "What the agent did, e.g. \"restart attempt 1 of 3\""},
	{".Reason", "Why a repair failed or was skipped"},
	{".Top", "The heaviest processes when a CPU, memory, swap or load rule fired, one per line (may be empty)"},
	{".Findings", "Vulnerable or unsupported software of a security alert, one per line (may be empty)"},
	{".URL", "Link to the incident in the dashboard (may be empty)"},
	{".Time", "When it happened, UTC"},
	{".Color", "A colour for the severity (HTML only)"},
	{".Icon", "An emoji for the event and severity, e.g. 🔴 for a critical problem"},
}

var defaultTitles = map[string]string{
	EventOpened:        "Problem detected",
	EventHealSucceeded: "Repaired automatically",
	EventHealFailed:    "Automatic repair failed",
	EventResolved:      "Resolved",
	EventTest:          "Test message",
	EventChannelDown:   "Notification channel failing",
}

// TitleEvents lists the events in the order the editor shows them.
var TitleEvents = []string{EventOpened, EventHealSucceeded, EventHealFailed, EventResolved, EventTest, EventChannelDown}

const defaultSubject = `[{{upper .Severity}}] {{.Title}}: {{.Server}}{{if .Service}} / {{.Service}}{{end}}`

const defaultText = `{{.Icon}} [{{upper .Severity}}] {{.Title}}

Server:    {{.Server}}
{{- if .Service}}
Service:   {{.Service}}{{end}}
{{- if .What}}
Problem:   {{.What}}{{end}}
{{- if .Action}}
Action:    {{.Action}}{{end}}
{{- if .Reason}}
Reason:    {{.Reason}}{{end}}
{{- if .Top}}

Top processes:
{{.Top}}
{{end}}
{{- if .Findings}}

What to update:
{{.Findings}}
{{end}}
{{- if .Rule}}
Rule:      {{.Rule}}{{end}}
Time:      {{.Time}}
{{- if .URL}}

Open the incident: {{.URL}}{{end}}
`

const defaultTelegram = `{{.Icon}} <b>{{.Title}}</b>
<b>{{.Server}}</b>{{if .Service}} › {{.Service}}{{end}}  ·  #{{.Severity}}
{{- if .What}}

<b>Problem</b>
{{.What}}{{end}}
{{- if .Action}}

<b>Action</b>
{{.Action}}{{end}}
{{- if .Reason}}

<b>Reason</b>
<code>{{.Reason}}</code>{{end}}
{{- if .Top}}

<b>Top processes</b>
<code>{{.Top}}</code>{{end}}
{{- if .Findings}}

<b>What to update</b>
{{.Findings}}{{end}}
{{- if .Rule}}

<b>Rule:</b> {{.Rule}}{{end}}

🕒 {{.Time}}
{{- if .URL}}
🔗 <a href="{{.URL}}">Open the incident</a>{{end}}
`

const defaultHTML = `<!DOCTYPE html>
<html>
<body style="margin:0;padding:0;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#18181b;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f4f4f5;padding:24px 12px;">
<tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;background:#ffffff;border-radius:8px;overflow:hidden;border:1px solid #e4e4e7;">
  <tr><td style="background:{{.Color}};height:6px;font-size:0;line-height:0;">&nbsp;</td></tr>
  <tr><td style="padding:24px 28px 8px;">
    <div style="font-size:12px;font-weight:600;letter-spacing:.06em;text-transform:uppercase;color:{{.Color}};">{{.Severity}}</div>
    <div style="font-size:20px;font-weight:600;margin-top:4px;">{{.Title}}</div>
    <div style="font-size:15px;color:#52525b;margin-top:4px;">{{.Server}}{{if .Service}} &middot; {{.Service}}{{end}}</div>
  </td></tr>
  <tr><td style="padding:12px 28px 8px;">
    <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="font-size:14px;border-collapse:collapse;">
      {{if .What}}<tr><td style="padding:8px 0;color:#71717a;width:110px;vertical-align:top;border-top:1px solid #f4f4f5;">Problem</td><td style="padding:8px 0;border-top:1px solid #f4f4f5;">{{.What}}</td></tr>{{end}}
      {{if .Action}}<tr><td style="padding:8px 0;color:#71717a;vertical-align:top;border-top:1px solid #f4f4f5;">Action</td><td style="padding:8px 0;border-top:1px solid #f4f4f5;">{{.Action}}</td></tr>{{end}}
      {{if .Reason}}<tr><td style="padding:8px 0;color:#71717a;vertical-align:top;border-top:1px solid #f4f4f5;">Reason</td><td style="padding:8px 0;border-top:1px solid #f4f4f5;">{{.Reason}}</td></tr>{{end}}
      {{if .Top}}<tr><td style="padding:8px 0;color:#71717a;vertical-align:top;border-top:1px solid #f4f4f5;">Top processes</td><td style="padding:8px 0;border-top:1px solid #f4f4f5;white-space:pre-line;font-family:ui-monospace,Menlo,Consolas,monospace;font-size:13px;">{{.Top}}</td></tr>{{end}}
      {{if .Findings}}<tr><td style="padding:8px 0;color:#71717a;vertical-align:top;border-top:1px solid #f4f4f5;">What to update</td><td style="padding:8px 0;border-top:1px solid #f4f4f5;white-space:pre-line;">{{.Findings}}</td></tr>{{end}}
      {{if .Rule}}<tr><td style="padding:8px 0;color:#71717a;vertical-align:top;border-top:1px solid #f4f4f5;">Rule</td><td style="padding:8px 0;border-top:1px solid #f4f4f5;">{{.Rule}}</td></tr>{{end}}
      <tr><td style="padding:8px 0;color:#71717a;vertical-align:top;border-top:1px solid #f4f4f5;">Time</td><td style="padding:8px 0;border-top:1px solid #f4f4f5;">{{.Time}}</td></tr>
    </table>
  </td></tr>
  {{if .URL}}<tr><td style="padding:12px 28px 28px;">
    <a href="{{.URL}}" style="display:inline-block;background:#18181b;color:#ffffff;text-decoration:none;font-size:14px;font-weight:600;padding:10px 18px;border-radius:6px;">Open incident</a>
  </td></tr>{{else}}<tr><td style="padding:0 0 20px;"></td></tr>{{end}}
</table>
<div style="font-size:12px;color:#a1a1aa;margin-top:12px;">Sent by Mendwatch</div>
</td></tr>
</table>
</body>
</html>
`

// DefaultTemplates are the built-in templates.
func DefaultTemplates() Templates {
	titles := make(map[string]string, len(defaultTitles))
	for k, v := range defaultTitles {
		titles[k] = v
	}
	return Templates{Titles: titles, Subject: defaultSubject, Text: defaultText, HTML: defaultHTML, Telegram: defaultTelegram}
}

// WithDefaults fills every empty field from the defaults.
func (t Templates) WithDefaults() Templates {
	d := DefaultTemplates()
	for k, v := range t.Titles {
		if strings.TrimSpace(v) != "" {
			d.Titles[k] = v
		}
	}
	if strings.TrimSpace(t.Subject) != "" {
		d.Subject = t.Subject
	}
	if strings.TrimSpace(t.Text) != "" {
		d.Text = t.Text
	}
	if strings.TrimSpace(t.HTML) != "" {
		d.HTML = t.HTML
	}
	if strings.TrimSpace(t.Telegram) != "" {
		d.Telegram = t.Telegram
	}
	return d
}

var funcs = map[string]any{"upper": strings.ToUpper, "lower": strings.ToLower}

// Template size limits keep a pasted mistake from bloating every delivery.
const (
	MaxTitle   = 200
	MaxSubject = 500
	MaxText    = 8 << 10
	MaxHTML    = 64 << 10
)

// Validate parses every template and renders it against each event's sample.
func (t Templates) Validate() error {
	for _, ev := range TitleEvents {
		if len(t.Titles[ev]) > MaxTitle {
			return fmt.Errorf("title for %s is longer than %d characters", ev, MaxTitle)
		}
	}
	switch {
	case len(t.Subject) > MaxSubject:
		return fmt.Errorf("subject is longer than %d characters", MaxSubject)
	case len(t.Text) > MaxText:
		return fmt.Errorf("text template is longer than %d bytes", MaxText)
	case len(t.HTML) > MaxHTML:
		return fmt.Errorf("HTML template is longer than %d bytes", MaxHTML)
	case len(t.Telegram) > MaxText:
		return fmt.Errorf("Telegram template is longer than %d bytes", MaxText)
	}
	for _, ev := range TitleEvents {
		if _, err := t.WithDefaults().Render(SampleAlert(ev)); err != nil {
			return err
		}
	}
	return nil
}

// Render fills the templates with an alert.
func (t Templates) Render(a Alert) (Rendered, error) {
	d := data(a, t.Titles)
	var out Rendered
	var err error
	if out.Subject, err = execText("subject", t.Subject, d); err != nil {
		return out, err
	}
	out.Subject = strings.Join(strings.Fields(out.Subject), " ")
	if out.Text, err = execText("text", t.Text, d); err != nil {
		return out, err
	}
	out.Text = strings.TrimSpace(out.Text) + "\n"
	if out.HTML, err = execHTML("HTML", t.HTML, d); err != nil {
		return out, err
	}
	if out.Telegram, err = execHTML("Telegram", t.Telegram, d); err != nil {
		return out, err
	}
	out.Telegram = strings.TrimSpace(out.Telegram)
	return out, nil
}

// MustRender renders with t and falls back to the defaults if t fails, so a
// broken stored template never stops an alert.
func (t Templates) MustRender(a Alert) Rendered {
	r, err := t.WithDefaults().Render(a)
	if err == nil {
		return r
	}
	r, err = DefaultTemplates().Render(a)
	if err != nil {
		panic("notify: default templates do not render: " + err.Error())
	}
	return r
}

func execText(name, src string, d Data) (string, error) {
	tpl, err := texttemplate.New(name).Funcs(funcs).Option("missingkey=error").Parse(src)
	if err != nil {
		return "", templateError(name, err)
	}
	var b bytes.Buffer
	if err := tpl.Execute(&b, d); err != nil {
		return "", templateError(name, err)
	}
	return b.String(), nil
}

func execHTML(name, src string, d Data) (string, error) {
	tpl, err := htmltemplate.New(strings.ToLower(name)).Funcs(funcs).Option("missingkey=error").Parse(src)
	if err != nil {
		return "", templateError(name, err)
	}
	var b bytes.Buffer
	if err := tpl.Execute(&b, d); err != nil {
		return "", templateError(name, err)
	}
	return b.String(), nil
}

func templateError(name string, err error) error {
	msg := err.Error()
	// "template: text:3:12: executing ..." reads better without the package prefix.
	msg = strings.TrimPrefix(msg, "template: ")
	return errors.New(name + " template: " + msg)
}

var severityIcons = map[string]string{"critical": "🔴", "warning": "🟠", "info": "🔵"}

var eventIcons = map[string]string{
	EventHealSucceeded: "🛠️",
	EventHealFailed:    "🚨",
	EventResolved:      "✅",
	EventTest:          "🧪",
	EventChannelDown:   "📵",
}

func icon(event, severity string) string {
	if i, ok := eventIcons[event]; ok {
		return i
	}
	if i, ok := severityIcons[severity]; ok {
		return i
	}
	return "🔔"
}

var severityColors = map[string]string{"critical": "#dc2626", "warning": "#d97706", "info": "#2563eb"}

func data(a Alert, titles map[string]string) Data {
	sev := a.Severity
	if sev == "" {
		sev = "info"
	}
	title := titles[a.Event]
	if title == "" {
		title = defaultTitles[a.Event]
	}
	if title == "" {
		title = a.Event
	}
	color := severityColors[sev]
	if a.Event == EventResolved || a.Event == EventHealSucceeded {
		color = "#16a34a"
	}
	if color == "" {
		color = severityColors["info"]
	}
	at := ""
	if !a.At.IsZero() {
		at = a.At.UTC().Format("2006-01-02 15:04:05 UTC")
	}
	return Data{
		Icon:  icon(a.Event, sev),
		Event: a.Event, Title: title, Severity: sev, Server: a.Server, Service: a.Service, Rule: a.Rule,
		What: a.What, Action: a.Action, Reason: a.Reason, Top: a.Top, Findings: a.Findings, URL: a.IncidentURL, Time: at, Color: color,
	}
}

// SampleAlert is a realistic alert for previews and validation.
func SampleAlert(event string) Alert {
	a := Alert{
		Event: event, Severity: "critical", Server: "web-01", Service: "nginx", Rule: "nginx is down",
		What: "nginx is stopped", IncidentURL: "https://mendwatch.example.com/incidents/42",
		At: time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC),
	}
	switch event {
	case EventHealSucceeded:
		a.Action = "restart attempt 1 of 3"
	case EventHealFailed:
		a.Action = "restart attempt 3 of 3"
		a.Reason = "nginx: [emerg] unknown directive \"servr\" in /www/server/nginx/conf/nginx.conf:12"
	case EventResolved:
		a.Severity = "warning"
	case EventTest:
		a = Alert{Event: event, Severity: "info", Server: "Ops email", At: a.At}
	case EventChannelDown:
		a = Alert{Event: event, Severity: "critical", Server: "Ops Telegram", What: "telegram: 401 Unauthorized",
			Reason: "3 consecutive failures", At: a.At}
	}
	return a
}
