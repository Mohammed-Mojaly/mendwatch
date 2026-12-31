package settings

import (
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type SettingsInput struct {
	HubURL         string `json:"hub_url"`
	OfflineSeconds int    `json:"offline_seconds"`
	RawHours       int    `json:"retention_raw_hours"`
	MinuteDays     int    `json:"retention_minute_days"`
	HourDays       int    `json:"retention_hour_days"`
	AllowInsecure  bool   `json:"allow_insecure_agents"`
	SecurityScan   bool   `json:"security_scan"`
}

func (f *SettingsInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.HubURL, rule.Required, rule.Max(255), rule.URLSchemes("https", "http")),
		rule.Field(&f.OfflineSeconds, rule.Min(20), rule.Max(3600)),
		rule.Field(&f.RawHours, rule.Min(1), rule.Max(168)),
		rule.Field(&f.MinuteDays, rule.Min(1), rule.Max(90)),
		rule.Field(&f.HourDays, rule.Min(7), rule.Max(1825)),
	)
}

func Edit(r *web.Request) *web.Response {
	s, err := actions.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Settings/Edit", inertia.Props{"settings": s, "release_url": actions.AgentDownloadURL(r, s)})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[SettingsInput]()
	if err != nil {
		return web.Fail(err)
	}
	s := actions.Settings{HubURL: strings.TrimRight(form.HubURL, "/"), OfflineSeconds: form.OfflineSeconds, RawHours: form.RawHours,
		MinuteDays: form.MinuteDays, HourDays: form.HourDays, AllowInsecure: form.AllowInsecure, SecurityScan: form.SecurityScan}
	if err := actions.SaveSettings(r, s); err != nil {
		return web.Fail(err)
	}
	if err := actions.RequestSecurityScan(r); err != nil { // applies the security switch right away
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "settings.updated", "settings", "", map[string]any{"settings": s})
	inertia.Flash(r, "success", "saved")
	return web.Back()
}
