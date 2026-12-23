// Package httpx holds JSON request/response helpers shared by all modules.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// Error is an API error that maps to the shared error envelope.
type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string // optional per-field validation messages
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Common constructors.
func BadRequest(msg string) *Error   { return &Error{Status: 400, Code: "bad_request", Message: msg} }
func Unauthorized(msg string) *Error { return &Error{Status: 401, Code: "unauthorized", Message: msg} }
func Forbidden(msg string) *Error    { return &Error{Status: 403, Code: "forbidden", Message: msg} }
func NotFound(msg string) *Error     { return &Error{Status: 404, Code: "not_found", Message: msg} }
func Conflict(code, msg string) *Error {
	return &Error{Status: 409, Code: code, Message: msg}
}
func Validation(fields map[string]string) *Error {
	return &Error{Status: 422, Code: "validation_failed", Message: "some fields are invalid", Fields: fields}
}

// WriteJSON writes v with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes err in the shared envelope. Unknown errors become a generic
// 500 so internal details are never exposed to clients.
func WriteError(w http.ResponseWriter, err error) {
	var he *Error
	if !errors.As(err, &he) {
		he = &Error{Status: 500, Code: "internal", Message: "internal server error"}
	}
	body := map[string]any{"code": he.Code, "message": he.Message}
	if len(he.Fields) > 0 {
		body["fields"] = he.Fields
	}
	WriteJSON(w, he.Status, map[string]any{"error": body})
}

// DecodeJSON reads one JSON object (max 1 MiB, no unknown fields) into dst.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return BadRequest("request body is not valid JSON for this endpoint")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return BadRequest("request body must contain a single JSON object")
	}
	return nil
}
