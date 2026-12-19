package appmagic

import (
	"encoding/json"
	"fmt"
)

// APIError is a response AppMagic answered with an error status.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("AppMagic returned %d", e.Status)
	}

	return fmt.Sprintf("AppMagic returned %d: %s", e.Status, e.Message)
}

// CheckResponse returns an *APIError for an error status, with the message
// of AppMagic's error body ({"code", "message"}), and nil for a good one.
func CheckResponse(status int, body []byte) error {
	if status >= 200 && status <= 299 {
		return nil
	}

	var e struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &e)

	return &APIError{Status: status, Message: e.Message}
}
