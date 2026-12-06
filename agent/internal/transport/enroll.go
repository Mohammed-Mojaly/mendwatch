// Package transport connects the agent to the hub: enrollment, the
// WebSocket session, reconnects, and buffering of metrics and events.
package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/config"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// Enroll exchanges a one-time token for agent credentials.
func Enroll(ctx context.Context, client *http.Client, hubURL string, insecure bool, req protocol.EnrollRequest) (protocol.EnrollResponse, error) {
	var resp protocol.EnrollResponse
	if err := config.CheckHubURL(hubURL, insecure); err != nil {
		return resp, err
	}
	if err := req.Validate(); err != nil {
		return resp, err
	}
	endpoint, err := endpointURL(hubURL, protocol.EnrollPath)
	if err != nil {
		return resp, err
	}
	body, err := json.Marshal(req)
	if err != nil {
		return resp, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return resp, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	if client == nil {
		client = http.DefaultClient
	}
	hres, err := client.Do(hreq)
	if err != nil {
		return resp, fmt.Errorf("enroll: %w", err)
	}
	defer hres.Body.Close()
	data, err := io.ReadAll(io.LimitReader(hres.Body, 64*1024))
	if err != nil {
		return resp, err
	}
	if hres.StatusCode != http.StatusOK && hres.StatusCode != http.StatusCreated {
		return resp, fmt.Errorf("enroll: hub answered %s: %s", hres.Status, strings.TrimSpace(string(data)))
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return resp, fmt.Errorf("enroll: bad response: %w", err)
	}
	if resp.AgentID == "" || resp.Secret == "" || strings.Contains(resp.AgentID, ".") {
		return resp, errors.New("enroll: hub returned invalid credentials")
	}
	return resp, nil
}

// endpointURL joins a protocol path onto the hub URL, keeping any base path.
func endpointURL(hub, path string) (string, error) {
	u, err := url.Parse(hub)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid hub URL %q", hub)
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + path
	u.RawQuery, u.Fragment = "", ""
	return u.String(), nil
}

// ConnectURL returns the WebSocket URL of the hub: wss:// for https://, ws:// for http://.
func ConnectURL(hub string) (string, error) {
	s, err := endpointURL(hub, protocol.ConnectPath)
	if err != nil {
		return "", err
	}
	switch {
	case strings.HasPrefix(s, "https://"):
		return "wss://" + strings.TrimPrefix(s, "https://"), nil
	case strings.HasPrefix(s, "http://"):
		return "ws://" + strings.TrimPrefix(s, "http://"), nil
	}
	return "", fmt.Errorf("unsupported hub URL scheme in %q", hub)
}
