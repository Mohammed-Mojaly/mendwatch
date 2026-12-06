package locales

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/middleware"
)

type Choice struct {
	Locale string `json:"locale"`
}

func (f *Choice) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Locale, rule.Required, rule.In(middleware.Locales...)))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Choice]()
	if err != nil {
		return web.Fail(err)
	}
	middleware.SetLocale(r, form.Locale)
	return web.Back()
}
