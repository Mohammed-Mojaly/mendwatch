// Package telegram sends alerts through the Telegram Bot API.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/internal/notify"
)

// DefaultAPI is the Bot API base URL.
const DefaultAPI = "https://api.telegram.org"

// Config is stored encrypted in the channel row.
type Config struct {
	BotToken string `json:"bot_token"`
	ChatID   string `json:"chat_id"`
}

var tokenPattern = regexp.MustCompile(`^[0-9]{3,20}:[A-Za-z0-9_-]{20,100}$`)
var chatPattern = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z0-9_]{5,64})$`)

// Validate checks the config before it is saved.
func (c Config) Validate() error {
	if !tokenPattern.MatchString(c.BotToken) {
		return errors.New("bot token looks invalid (expected 123456:ABC...)")
	}
	if !chatPattern.MatchString(c.ChatID) {
		return errors.New("chat id must be a number or @channelname")
	}
	return nil
}

// RecipientKey identifies a chat across channels for deduplication.
func RecipientKey(chatID string) string { return "telegram:" + strings.TrimSpace(chatID) }

// Client talks to the Bot API.
type Client struct {
	API  string
	HTTP *http.Client
}

// NewClient returns a client for the public Bot API.
func NewClient() *Client {
	return &Client{API: DefaultAPI, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// Sender sends to one chat with one bot.
type Sender struct {
	client *Client
	cfg    Config
}

// New returns a sender for cfg.
func (c *Client) New(cfg Config) *Sender { return &Sender{client: c, cfg: cfg} }

var _ notify.Notifier = (*Sender)(nil)

// Send posts msg to the configured chat. msg.Recipient is ignored: the chat is the recipient.
// msg.HTML, when set, is sent as Telegram HTML; if Telegram cannot parse it
// (a custom template with an unsupported tag), the plain text goes instead.
func (s *Sender) Send(ctx context.Context, msg notify.Message) error {
	if html := strings.TrimSpace(msg.HTML); html != "" && len(html) <= 4096 {
		err := s.send(ctx, html, "HTML")
		if err == nil || !strings.Contains(err.Error(), "can't parse entities") {
			return err
		}
	}
	text := msg.Text
	if len(text) > 4000 {
		text = text[:4000]
	}
	return s.send(ctx, text, "")
}

func (s *Sender) send(ctx context.Context, text, mode string) error {
	payload := map[string]any{"chat_id": s.cfg.ChatID, "text": text, "disable_web_page_preview": true}
	if mode != "" {
		payload["parse_mode"] = mode
	}
	var res struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	return s.client.call(ctx, s.cfg.BotToken, "sendMessage", payload, &res)
}

// Chat is a chat that has messaged the bot.
type Chat struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

// DetectChats lists chats from recent updates, so the user can pick a chat ID
// after sending the bot a message.
func (c *Client) DetectChats(ctx context.Context, token string) ([]Chat, error) {
	if !tokenPattern.MatchString(token) {
		return nil, errors.New("bot token looks invalid")
	}
	var res struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      []struct {
			Message       *update `json:"message"`
			ChannelPost   *update `json:"channel_post"`
			MyChatMember  *update `json:"my_chat_member"`
			EditedMessage *update `json:"edited_message"`
		} `json:"result"`
	}
	if err := c.call(ctx, token, "getUpdates", map[string]any{"limit": 100}, &res); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var chats []Chat
	for _, u := range res.Result {
		for _, m := range []*update{u.Message, u.ChannelPost, u.MyChatMember, u.EditedMessage} {
			if m == nil {
				continue
			}
			id := strconv.FormatInt(m.Chat.ID, 10)
			if seen[id] {
				continue
			}
			seen[id] = true
			title := m.Chat.Title
			if title == "" {
				title = strings.TrimSpace(m.Chat.FirstName + " " + m.Chat.LastName)
			}
			if title == "" && m.Chat.Username != "" {
				title = "@" + m.Chat.Username
			}
			chats = append(chats, Chat{ID: id, Title: title, Type: m.Chat.Type})
		}
	}
	return chats, nil
}

type update struct {
	Chat struct {
		ID        int64  `json:"id"`
		Type      string `json:"type"`
		Title     string `json:"title"`
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	} `json:"chat"`
}

func (c *Client) call(ctx context.Context, token, method string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.API+"/bot"+token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("telegram %s: %s", method, redact(err.Error(), token))
	}
	defer resp.Body.Close()

	var envelope struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	raw := new(bytes.Buffer)
	if _, err := raw.ReadFrom(http.MaxBytesReader(nil, resp.Body, 4<<20)); err != nil {
		return fmt.Errorf("telegram %s: read response: %w", method, err)
	}
	_ = json.Unmarshal(raw.Bytes(), &envelope)
	if resp.StatusCode != http.StatusOK || !envelope.OK {
		desc := envelope.Description
		if desc == "" {
			desc = resp.Status
		}
		return fmt.Errorf("telegram %s: %s", method, desc)
	}
	return json.Unmarshal(raw.Bytes(), out)
}

func redact(s, token string) string { return strings.ReplaceAll(s, token, "<token>") }
