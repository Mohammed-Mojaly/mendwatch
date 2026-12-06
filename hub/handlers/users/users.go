package users

import (
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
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

type NewUser struct {
	Name                 string `json:"name"`
	Email                string `json:"email"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

func (f *NewUser) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Password, rule.Same(&f.PasswordConfirmation)),
	)
}

func Index(r *web.Request) *web.Response {
	list, err := model.Query[models.User]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Users/Index", inertia.Props{"users": list})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewUser]()
	if err != nil {
		return web.Fail(err)
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	user := models.User{Name: form.Name, Email: strings.ToLower(strings.TrimSpace(form.Email)), Password: hashed, EmailVerifiedAt: &now}
	err = model.Create(r, &user)
	if db.IsUniqueViolation(err) {
		return web.Fail(support.FieldError("email", "A user with this email already exists."))
	}
	if err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "user.created", "user", strconv.FormatInt(user.ID, 10), map[string]any{"email": user.Email})
	inertia.Flash(r, "success", "saved")
	return web.Redirect("/users")
}

func Destroy(r *web.Request) *web.Response {
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if me := models.CurrentUser(r); me != nil && me.ID == user.ID {
		return web.Abort(http.StatusForbidden)
	}
	if err := model.Delete(r, &user); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "user.deleted", "user", strconv.FormatInt(user.ID, 10), map[string]any{"email": user.Email})
	inertia.Flash(r, "success", "deleted")
	return web.Redirect("/users")
}
