package httpx

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/utils/v2"
)

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// APIError is an HTTP error returned by route handlers and middleware so
// Fiber's ErrorHandler can write a consistent JSON envelope and log server-side
// causes centrally.
type APIError struct {
	Status  int
	Code    string
	Message string
	Err     error
}

func (e *APIError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *APIError) Unwrap() error {
	return e.Err
}

// NewError creates an APIError with an HTTP status, machine-readable code, and
// client-safe message.
func NewError(status int, code, message string) *APIError {
	return &APIError{
		Status:  status,
		Code:    code,
		Message: message,
	}
}

// WrapError creates an APIError that preserves an underlying cause for
// server-side logging without exposing it to clients.
func WrapError(status int, code, message string, err error) *APIError {
	return &APIError{
		Status:  status,
		Code:    code,
		Message: message,
		Err:     err,
	}
}

// ErrorHandler handles all errors returned from Fiber route handlers and
// middleware, returning the standard {"error":{"code":"...","message":"..."}}
// envelope and logging 5xx failures centrally.
func ErrorHandler(c fiber.Ctx, err error) error {
	if err == nil {
		return nil
	}

	status := fiber.StatusInternalServerError
	code := "internal_error"
	message := "Internal server error"
	logErr := err

	var apiErr *APIError
	var fiberErr *fiber.Error

	switch {
	case errors.As(err, &apiErr) && apiErr != nil:
		if apiErr.Status != 0 {
			status = apiErr.Status
		}
		if apiErr.Code != "" {
			code = apiErr.Code
		} else {
			code = statusErrorCode(status)
		}
		if apiErr.Message != "" {
			message = apiErr.Message
		} else if status >= fiber.StatusInternalServerError {
			message = "Internal server error"
		} else {
			message = utils.StatusMessage(status)
		}
		if apiErr.Err != nil {
			logErr = apiErr.Err
		} else {
			logErr = apiErr
		}

	case errors.As(err, &fiberErr) && fiberErr != nil:
		if fiberErr.Code != 0 {
			status = fiberErr.Code
		}
		code = statusErrorCode(status)
		if status >= fiber.StatusInternalServerError {
			message = "Internal server error"
		} else if fiberErr.Message != "" {
			message = fiberErr.Message
		} else {
			message = utils.StatusMessage(status)
		}
	}

	if status >= fiber.StatusInternalServerError {
		slog.Error("request failed",
			"method", c.Method(),
			"path", c.Path(),
			"status", status,
			"code", code,
			"error", logErr,
		)
	}

	return c.Status(status).JSON(fiber.Map{
		"error": errorBody{
			Code:    code,
			Message: message,
		},
	})
}

func statusErrorCode(status int) string {
	if status == fiber.StatusInternalServerError {
		return "internal_error"
	}
	msg := utils.StatusMessage(status)
	if msg == "" {
		return "internal_error"
	}
	replacer := strings.NewReplacer(" ", "_", "-", "_")
	return strings.ToLower(replacer.Replace(msg))
}
