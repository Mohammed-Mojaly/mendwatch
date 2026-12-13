package setup

import (
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support"
)

type Admin struct {
	Name                 string `json:"name"`
	Email                string `json:"email" transform:"lowercase"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
	HubURL               string `json:"hub_url"`
	SetupCode            string `json:"setup_code"`
}

func (f *Admin) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Password, rule.Same(&f.PasswordConfirmation)),
		rule.Field(&f.HubURL, rule.Required, rule.URLSchemes("https", "http"), rule.Max(255)),
		rule.Field(&f.SetupCode, rule.Required, rule.Max(64)),
	)
}

func Create(r *web.Request) *web.Response {
	done, err := actions.SetupComplete(r)
	if err != nil {
		return web.Fail(err)
	}
	if done {
		return web.Redirect("/login")
	}
	actions.SetupCode(r) // logged now, so it is in the log when the operator looks
	settings, err := actions.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Setup", inertia.Props{"hub_url": settings.HubURL})
}

func Store(r *web.Request) *web.Response {
	done, err := actions.SetupComplete(r)
	if err != nil {
		return web.Fail(err)
	}
	if done {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[Admin]()
	if err != nil {
		return web.Fail(err)
	}
	if !actions.SetupCodeMatches(r, form.SetupCode) {
		return web.Fail(support.FieldError("setup_code", "This is not the setup code in the hub's log."))
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	user := models.User{Name: form.Name, Email: form.Email, Password: hashed, EmailVerifiedAt: &now}
	if err := model.Create(r, &user); err != nil {
		return web.Fail(err)
	}

	settings, err := actions.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	settings.HubURL = strings.TrimRight(form.HubURL, "/")
	if err := actions.SaveSettings(r, settings); err != nil {
		return web.Fail(err)
	}
	if err := actions.SeedDefaultRules(r); err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, true); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, &user, r.IP(), "setup.completed", "user", "", nil)
	return web.Redirect("/")
}
