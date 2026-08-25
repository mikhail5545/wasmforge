/*
 * Copyright (c) 2026. Mikhail Kulik.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package errors

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidArgument invalid argument passed, invalid argument format error.
	ErrInvalidArgument = errors.New("invalid argument")
	// ErrValidationFailed argument is well-formatted, but conflicts with the validation rules error.
	ErrValidationFailed = errors.New("validation failed")
	// ErrNotFound resource not found error.
	ErrNotFound = errors.New("not found")
	// ErrConflict resource state conflict error.
	ErrConflict = errors.New("state conflict")
	// ErrAlreadyExists resource already exists error.
	ErrAlreadyExists = errors.New("already exists")
	// ErrPermissionDenied caller is not allowed to use this error.
	ErrPermissionDenied = errors.New("permission denied")
	// ErrTooManyRequests request is rate limited error.
	ErrTooManyRequests = errors.New("too many requests")
	// ErrUnimplemented functionality is not implemented error.
	ErrUnimplemented = errors.New("unimplemented")
	// ErrCanceled request context cancelled error.
	ErrCanceled = errors.New("context cancelled")
	// ErrUnavailable external service error.
	ErrUnavailable = errors.New("unavailable")
	// ErrSizeLimitExceeded uploaded file size exceeds the configured limit error.
	ErrSizeLimitExceeded = errors.New("size limit exceeded")
)

var ErrorAliases = map[error]string{
	ErrInvalidArgument:   "INVALID_ARGUMENT",
	ErrValidationFailed:  "VALIDATION_FAILED",
	ErrNotFound:          "NOT_FOUND",
	ErrConflict:          "CONFLICT",
	ErrAlreadyExists:     "ALREADY_EXISTS",
	ErrPermissionDenied:  "PERMISSION_DENIED",
	ErrTooManyRequests:   "TOO_MANY_REQUESTS",
	ErrUnimplemented:     "UNIMPLEMENTED",
	ErrCanceled:          "CANCELED",
	ErrUnavailable:       "UNAVAILABLE",
	ErrSizeLimitExceeded: "SIZE_LIMIT_EXCEEDED",
}

type serviceError struct {
	err     error
	message string
	details any
}

func (e *serviceError) Error() string {
	if e.details != nil {
		return fmt.Sprintf("%v: %v - %v", e.err, e.message, e.details)
	}
	return e.err.Error()
}

func (e *serviceError) Unwrap() error {
	return e.err
}

func (e *serviceError) Details() any {
	return e.details
}

func (e *serviceError) Message() string {
	return e.message
}

// NewInvalidArgumentErrorUndetailed creates a new error with the ErrInvalidArgument type and the provided value as the message.
//
// Deprecated: use NewInvalidArgumentError instead.
func NewInvalidArgumentErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrInvalidArgument, v)
}

// NewNotFoundErrorUndetailed creates a new error with the ErrNotFound type and the provided value as the message.
//
// Deprecated: use NewNotFoundError instead.
func NewNotFoundErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrNotFound, v)
}

// NewConflictErrorUndetailed creates a new error with the ErrConflict type and the provided value as the message.
//
// Deprecated: use NewConflictError instead.
func NewConflictErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrConflict, v)
}

// NewAlreadyExistsErrorUndetailed creates a new error with the ErrAlreadyExists type and the provided value as the message.
//
// Deprecated: use NewAlreadyExistsError instead.
func NewAlreadyExistsErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrAlreadyExists, v)
}

// NewPermissionDeniedErrorUndetailed creates a new error with the ErrPermissionDenied type and the provided value as the message.
//
// Deprecated: use NewPermissionDeniedError instead.
func NewPermissionDeniedErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrPermissionDenied, v)
}

// NewTooManyRequestsErrorUndetailed creates a new error with the ErrTooManyRequests type and the provided value as the message.
//
// Deprecated: use NewTooManyRequestsError instead.
func NewTooManyRequestsErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrTooManyRequests, v)
}

// NewUnimplementedErrorUndetailed creates a new error with the ErrUnimplemented type and the provided value as the message.
//
// Deprecated: use NewUnimplementedError instead.
func NewUnimplementedErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrUnimplemented, v)
}

// NewCanceledErrorUndetailed creates a new error with the ErrCanceled type and the provided value as the message.
//
// Deprecated: use NewCanceledError instead.
func NewCanceledErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrCanceled, v)
}

// NewUnavailableErrorUndetailed creates a new error with the ErrUnavailable type and the provided value as the message.
//
// Deprecated: use NewUnavailableError instead.
func NewUnavailableErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrUnavailable, v)
}

// NewValidationErrorUndetailed creates a new error with the ErrValidationFailed type and the provided value as the message.
//
// Deprecated: use NewValidationError instead.
func NewValidationErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrValidationFailed, v)
}

// NewSizeLimitExceededErrorUndetailed creates a new error with the ErrSizeLimitExceeded type and the provided value as the message.
//
// Deprecated: use NewSizeLimitExceededError instead.
func NewSizeLimitExceededErrorUndetailed(v any) error {
	return fmt.Errorf("%w: %v", ErrSizeLimitExceeded, v)
}

// NewInvalidArgumentError creates a new error with the ErrInvalidArgument type and the provided message and details.
func NewInvalidArgumentError(message string, details ...any) error {
	return newError(ErrInvalidArgument, message, details...)
}

// NewNotFoundError creates a new error with the ErrNotFound type and the provided message and details.
func NewNotFoundError(message string, details ...any) error {
	return newError(ErrNotFound, message, details...)
}

// NewConflictError creates a new error with the ErrConflict type and the provided message and details.
func NewConflictError(message string, details ...any) error {
	return newError(ErrConflict, message, details...)
}

// NewAlreadyExistsError creates a new error with the ErrAlreadyExists type and the provided message and details.
func NewAlreadyExistsError(message string, details ...any) error {
	return newError(ErrAlreadyExists, message, details...)
}

// NewPermissionDeniedError creates a new error with the ErrPermissionDenied type and the provided message and details.
func NewPermissionDeniedError(message string, details ...any) error {
	return newError(ErrPermissionDenied, message, details...)
}

// NewTooManyRequestsError creates a new error with the ErrTooManyRequests type and the provided message and details.
func NewTooManyRequestsError(message string, details ...any) error {
	return newError(ErrTooManyRequests, message, details...)
}

// NewUnimplementedError creates a new error with the ErrUnimplemented type and the provided message and details.
func NewUnimplementedError(message string, details ...any) error {
	return newError(ErrUnimplemented, message, details...)
}

// NewCanceledError creates a new error with the ErrCanceled type and the provided message and details.
func NewCanceledError(message string, details ...any) error {
	return newError(ErrCanceled, message, details...)
}

// NewUnavailableError creates a new error with the ErrUnavailable type and the provided message and details.
func NewUnavailableError(message string, details ...any) error {
	return newError(ErrUnavailable, message, details...)
}

// NewValidationError creates a new error with the ErrValidationFailed type and the provided message and details.
func NewValidationError(message string, details ...any) error {
	return newError(ErrValidationFailed, message, details...)
}

// NewSizeLimitExceededError creates a new error with the ErrSizeLimitExceeded type and the provided message and details.
func NewSizeLimitExceededError(message string, details ...any) error {
	return newError(ErrSizeLimitExceeded, message, details...)
}

func newError(err error, message string, details ...any) error {
	if len(details) == 0 {
		return &serviceError{err: err, message: message, details: nil}
	}
	if len(details) == 1 {
		return &serviceError{err: err, message: message, details: details[0]}
	}
	return &serviceError{err: err, message: message, details: details}
}
