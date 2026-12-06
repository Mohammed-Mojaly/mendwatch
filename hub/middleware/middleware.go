package middleware

import (
	"strings"

	"go.laravel.com/web"

	"app/actions"
)

// Locales the dashboard is translated into.
var Locales = []string{"en", "ar"}

const localeKey = "locale"

// LocaleOf returns the request's dashboard language.
func LocaleOf(r *web.Request) string {
	if v, ok := r.Session().Get(localeKey).(string); ok && isLocale(v) {
		return v
	}
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "ar") {
		return "ar"
	}
	return "en"
}

// SetLocale stores the dashboard language.
func SetLocale(r *web.Request, locale string) {
	if isLocale(locale) {
		r.Session().Put(localeKey, locale)
	}
}

func isLocale(v string) bool {
	for _, l := range Locales {
		if l == v {
			return true
		}
	}
	return false
}

// RequireSetup sends every visitor to the first-run page until an admin exists.
type RequireSetup struct{}

func (RequireSetup) Handle(r *web.Request, next web.Next) *web.Response {
	done, err := actions.SetupComplete(r)
	if err != nil {
		return web.Fail(err)
	}
	if !done {
		return web.Redirect("/setup")
	}
	return next(r)
}
