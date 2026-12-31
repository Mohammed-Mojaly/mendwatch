package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/metrics"
	"app/models"
	"app/services"
)

// Settings are the values an admin can change in the dashboard. Environment
// variables give the defaults; stored values win.
type Settings struct {
	HubURL         string `json:"hub_url"`
	OfflineSeconds int    `json:"offline_seconds"`
	RawHours       int    `json:"retention_raw_hours"`
	MinuteDays     int    `json:"retention_minute_days"`
	HourDays       int    `json:"retention_hour_days"`
	AllowInsecure  bool   `json:"allow_insecure_agents"`
	SecurityScan   bool   `json:"security_scan"`
}

// OfflineThreshold is the time without contact before a server is offline.
func (s Settings) OfflineThreshold() time.Duration {
	return time.Duration(s.OfflineSeconds) * time.Second
}

// Retention returns the metric retention.
func (s Settings) Retention() metrics.Retention {
	return metrics.Retention{
		Raw:    time.Duration(s.RawHours) * time.Hour,
		Minute: time.Duration(s.MinuteDays) * 24 * time.Hour,
		Hour:   time.Duration(s.HourDays) * 24 * time.Hour,
	}
}

// LoadSettings reads the stored settings over the environment defaults.
func LoadSettings(ctx context.Context) (Settings, error) {
	svc := services.From(ctx)
	s := Settings{
		HubURL:         svc.HubURL,
		OfflineSeconds: int(svc.OfflineThreshold.Seconds()),
		RawHours:       int(metrics.DefaultRetention.Raw.Hours()),
		MinuteDays:     int(metrics.DefaultRetention.Minute.Hours() / 24),
		HourDays:       int(metrics.DefaultRetention.Hour.Hours() / 24),
		AllowInsecure:  svc.AllowInsecure,
		SecurityScan:   true,
	}
	if s.HubURL == "" {
		s.HubURL = config.From(ctx).App.URL
	}

	rows, err := db.Select[struct {
		Key   string
		Value string
	}](ctx, "select key, value::text as value from settings")
	if err != nil {
		return s, fmt.Errorf("load settings: %w", err)
	}
	stored := map[string]json.RawMessage{}
	for _, r := range rows {
		stored[r.Key] = json.RawMessage(r.Value)
	}
	raw, _ := json.Marshal(s)
	merged := map[string]json.RawMessage{}
	_ = json.Unmarshal(raw, &merged)
	for k, v := range stored {
		merged[k] = v
	}
	raw, _ = json.Marshal(merged)
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, fmt.Errorf("decode settings: %w", err)
	}
	s.HubURL = strings.TrimRight(s.HubURL, "/")
	return s, nil
}

// SaveSettings stores every setting.
func SaveSettings(ctx context.Context, s Settings) error {
	raw, _ := json.Marshal(s)
	var values map[string]json.RawMessage
	_ = json.Unmarshal(raw, &values)
	for k, v := range values {
		_, err := db.Exec(ctx, `insert into settings (key, value, updated_at) values (?, ?::jsonb, ?)
			on conflict (key) do update set value = excluded.value, updated_at = excluded.updated_at`, k, string(v), date.Now(ctx))
		if err != nil {
			return fmt.Errorf("save setting %s: %w", k, err)
		}
	}
	return nil
}

// SetupComplete reports whether the first admin exists.
func SetupComplete(ctx context.Context) (bool, error) {
	n, err := db.SelectOne[int64](ctx, "select count(*) from users")
	return n > 0, err
}

// IncidentURL links to an incident in the dashboard.
func IncidentURL(s Settings, id int64) string {
	if s.HubURL == "" {
		return ""
	}
	return fmt.Sprintf("%s/incidents/%d", s.HubURL, id)
}

// Audit records an action in the audit log.
func Audit(ctx context.Context, user *models.User, ip, action, subjectType, subjectID string, details map[string]any) error {
	var userID *int64
	if user != nil {
		userID = &user.ID
	}
	if details == nil {
		details = map[string]any{}
	}
	_, err := db.Exec(ctx, `insert into audit_log (user_id, action, subject_type, subject_id, details, ip, created_at)
		values (?, ?, ?, ?, ?, ?, ?)`, userID, action, subjectType, subjectID, db.NewJSON(details), ip, date.Now(ctx))
	if err != nil {
		return fmt.Errorf("audit %s: %w", action, err)
	}
	return nil
}
