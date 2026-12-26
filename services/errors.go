package services

import "fmt"

// ValidationError merepresentasikan kesalahan validasi atau aturan bisnis checkout
// dengan peta error per field agar siap dikirim langsung sebagai prop `errors` di Inertia.
type ValidationError struct {
	Message string
	Errors  map[string]string
}

func (e *ValidationError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "Data checkout tidak valid."
}

// NewValidationError membuat ValidationError baru dengan salinan map errors.
func NewValidationError(message string, fieldErrors map[string]string) *ValidationError {
	copied := make(map[string]string, len(fieldErrors))
	for k, v := range fieldErrors {
		copied[k] = v
	}
	return &ValidationError{
		Message: message,
		Errors:  copied,
	}
}

func itemFieldKey(index int, field string) string {
	return fmt.Sprintf("items.%d.%s", index, field)
}
