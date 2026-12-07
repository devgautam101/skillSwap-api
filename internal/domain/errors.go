package domain

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Error struct {
	Status  int
	Code    string
	Message string
	Cause   error
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.Cause }

func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func MapError(err error) *Error {
	if err == nil {
		return nil
	}

	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return &Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "resource not found", Cause: err}
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return &Error{Status: http.StatusInternalServerError, Code: "INTERNAL_ERROR", Message: "an internal error occurred", Cause: err}
	}

	switch pgErr.Code {
	case "23505":
		switch pgErr.ConstraintName {
		case "users_email_key":
			return NewError(http.StatusConflict, "EMAIL_ALREADY_EXISTS", "email is already registered")
		case "users_username_key":
			return NewError(http.StatusConflict, "USERNAME_ALREADY_EXISTS", "username is already taken")
		case "uq_req_live":
			return NewError(http.StatusConflict, "LIVE_REQUEST_ALREADY_EXISTS", "an active request already exists for this skill")
		case "ratings_request_id_rater_id_key":
			return NewError(http.StatusConflict, "ALREADY_RATED", "you have already rated this session")
		case "skill_categories_name_key":
			return NewError(http.StatusConflict, "CATEGORY_ALREADY_EXISTS", "skill category already exists")
		default:
			return NewError(http.StatusConflict, "CONFLICT", "resource conflicts with an existing record")
		}
	case "23503":
		return NewError(http.StatusBadRequest, "INVALID_REFERENCE", "a referenced resource does not exist")
	case "22P02":
		return NewError(http.StatusBadRequest, "INVALID_INPUT", "an input value is invalid")
	case "P0001":
		return mapRaisedException(pgErr.Message)
	default:
		return &Error{Status: http.StatusInternalServerError, Code: "DATABASE_ERROR", Message: "a database operation failed", Cause: err}
	}
}

func mapRaisedException(message string) *Error {
	switch message {
	case "INSUFFICIENT_CREDITS":
		return NewError(http.StatusPaymentRequired, message, "not enough credits")
	case "REQUEST_NOT_FOUND", "USER_NOT_FOUND":
		return NewError(http.StatusNotFound, message, "resource not found")
	case "REQUEST_NOT_OPEN", "REQUEST_NOT_MATCHED", "REQUEST_NOT_CANCELLABLE":
		return NewError(http.StatusConflict, message, "the requested state transition is not allowed")
	case "CANNOT_ACCEPT_OWN_REQUEST", "REQUEST_NOT_COMPLETED", "CANNOT_DELETE_SELF", "DELTA_CANNOT_BE_ZERO", "USER_NOT_FOUND_OR_INSUFFICIENT_BALANCE":
		return NewError(http.StatusBadRequest, message, "the requested operation is invalid")
	case "PROVIDER_DOES_NOT_OFFER_SKILL", "PROVIDER_NOT_ELIGIBLE", "RATER_NOT_PART_OF_REQUEST", "UNAUTHORIZED_ADMIN":
		return NewError(http.StatusForbidden, message, "you are not allowed to perform this operation")
	default:
		return NewError(http.StatusBadRequest, "INVALID_OPERATION", "the requested operation could not be completed")
	}
}
