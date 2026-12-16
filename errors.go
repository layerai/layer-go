package layer

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// Error is an error response from the API, an RFC 9457 problem document.
// Branch on ErrorCode, not on Title or Detail, which are prose.
type Error struct {
	Status    int    `json:"status"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	ErrorCode string `json:"error_code"`

	// Field names the request field the error is about, when there is one.
	Field string `json:"field,omitempty"`

	// ExistingID names the object a 409 conflict is with, such as the
	// reference set that holds an external ref (EXTERNAL_REF_TAKEN).
	ExistingID string `json:"existing_id,omitempty"`

	// RetryAfter is how long the API asked to wait, from Retry-After.
	RetryAfter time.Duration `json:"-"`
}

func (e *Error) Error() string {
	if e.ErrorCode == "" {
		return fmt.Sprintf("layer: %d %s: %s", e.Status, e.Title, e.Detail)
	}

	return fmt.Sprintf("layer: %d %s: %s", e.Status, e.ErrorCode, e.Detail)
}

// Retryable reports whether the same request may succeed later: rate
// limiting, an idempotent request still running, or a server error. Any
// other conflict, such as a taken external ref, stands.
func (e *Error) Retryable() bool {
	switch {
	case e.Status == http.StatusTooManyRequests, e.Status >= 500:
		return true
	case e.Status == http.StatusConflict:
		return e.ErrorCode == "IDEMPOTENT_REQUEST_IN_PROGRESS"
	}

	return false
}

// CheckResponse returns nil for a 2xx response and an *Error otherwise, read
// from the problem document in body when there is one.
func CheckResponse(resp *http.Response, body []byte) error {
	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return nil
	}

	e := &Error{Status: resp.StatusCode, Title: http.StatusText(resp.StatusCode)}
	_ = json.Unmarshal(body, e)
	e.Status = resp.StatusCode

	if e.Detail == "" {
		e.Detail = string(body)
	}

	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
		e.RetryAfter = time.Duration(seconds) * time.Second
	}

	return e
}

// RunError is an inference that ended without outputs: failed, canceled or
// deleted. Code is the API's error_code, such as INSUFFICIENT_BALANCE or
// CONTENT_POLICY_VIOLATION.
type RunError struct {
	Status  string
	Code    string
	Message string
}

func (e *RunError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("layer: inference %s: %s", e.Status, e.Message)
	}

	return fmt.Sprintf("layer: inference %s (%s): %s", e.Status, e.Code, e.Message)
}
