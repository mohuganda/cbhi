package service

import "fmt"

// FieldError is a validation failure tied to one request field. It unwraps to
// its kind (for example ErrInvalidUser) so existing errors.Is checks still hold,
// and lets handlers report the failing field to clients.
type FieldError struct {
	Kind    error
	Field   string
	Message string
}

func (e *FieldError) Error() string { return fmt.Sprintf("%s: %s", e.Kind, e.Message) }

func (e *FieldError) Unwrap() error { return e.Kind }

func fieldError(kind error, field, message string) error {
	return &FieldError{Kind: kind, Field: field, Message: message}
}
