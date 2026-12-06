// Package support holds small helpers shared by handlers.
package support

import (
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// FieldError fails a form with one message on one field.
func FieldError(field, message string) error {
	var errs validation.Errors
	errs.Add(field, message)
	return &web.InputError{Fields: errs}
}
