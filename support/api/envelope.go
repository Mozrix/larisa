// Package api renders the application's JSON responses in one envelope so the
// API client can parse every success and every guard rejection the same way:
// {"status": ..., "message": ..., "data": ..., "error": ...}.
package api

import (
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

// pgNumericOverflow is PostgreSQL's SQLSTATE for a numeric out-of-range write.
const pgNumericOverflow = "22003"

// Envelope is the JSON body every endpoint returns. Data carries the payload on
// success, Error describes why a request was rejected. Code names the machine
// readable reason on the rejections that have one, so a client does not have to
// read the Indonesian message.
type Envelope struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
	Error   string `json:"error,omitempty"`
	Code    string `json:"code,omitempty"`
}

func OK(data any) *web.Response {
	return web.JSON(Envelope{Status: "success", Message: "OK", Data: data})
}

func Created(data any) *web.Response {
	return web.JSON(Envelope{Status: "success", Message: "Created", Data: data}).WithStatus(http.StatusCreated)
}

// Accepted reports work that started but carries no result yet, such as a
// sign-up whose OTP challenge still has to be verified.
func Accepted(message string) *web.Response {
	return web.JSON(Envelope{Status: "success", Message: message}).WithStatus(http.StatusAccepted)
}

func Unauthorized(message string) *web.Response {
	return failure(http.StatusUnauthorized, message, "")
}

func Forbidden(message string) *web.Response {
	return failure(http.StatusForbidden, message, "")
}

// ForbiddenCode is Forbidden with a machine-readable reason, used where the
// caller must tell one refusal from another, such as a sign-in that still owes
// an email OTP.
func ForbiddenCode(message, code string) *web.Response {
	return failure(http.StatusForbidden, message, code)
}

func NotFound(message string) *web.Response {
	return failure(http.StatusNotFound, message, "")
}

func Conflict(message string) *web.Response {
	return failure(http.StatusConflict, message, "")
}

func failure(status int, message, code string) *web.Response {
	return web.JSON(Envelope{Status: "error", Message: message, Error: message, Code: code}).WithStatus(status)
}

// Fail renders an error like web.Fail, except a PostgreSQL numeric overflow
// answers 422 instead of leaking a 500 for an out-of-range number.
func Fail(err error) *web.Response {
	var queryErr *db.QueryError
	if errors.As(err, &queryErr) && queryErr.Code == pgNumericOverflow {
		return web.Abortf(http.StatusUnprocessableEntity, "Nilai angka terlalu besar.")
	}

	return web.Fail(err)
}
