package apperrors

import "errors"

var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrNotFound        = errors.New("not found")
	ErrDenied          = errors.New("access denied")
	ErrConflict        = errors.New("conflict")
)
