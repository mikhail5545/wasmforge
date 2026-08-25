/*
 * Copyright (c) 2026. Mikhail Kulik
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published
 * by the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package errors

import (
	"encoding/json"
	"errors"
	"net/http"
)

type ErrorResponse struct {
	Error struct {
		Code    string `json:"code,omitempty"`
		Message string `json:"message,omitempty"`
		Details any    `json:"details,omitempty"`
	} `json:"error"`
}

type httpErrorMapping struct {
	err     error
	status  int
	message string
}

var httpErrorMappings = []httpErrorMapping{
	{err: ErrAlreadyExists, status: http.StatusConflict, message: "Already exists"},
	{err: ErrCanceled, status: http.StatusGatewayTimeout, message: "Context cancelled"},
	{err: ErrConflict, status: http.StatusConflict, message: "Resource conflict"},
	{err: ErrInvalidArgument, status: http.StatusBadRequest, message: "Invalid or malformed input"},
	{err: ErrNotFound, status: http.StatusNotFound, message: "Resource not found"},
	{err: ErrPermissionDenied, status: http.StatusForbidden, message: "Permission denied"},
	{err: ErrTooManyRequests, status: http.StatusTooManyRequests, message: "Rate limited"},
	{err: ErrUnimplemented, status: http.StatusNotImplemented, message: "Not implemented"},
	{err: ErrUnavailable, status: http.StatusServiceUnavailable, message: "External service unavailable"},
	{err: ErrValidationFailed, status: http.StatusBadRequest, message: "Unprocessable entity"},
	{err: ErrSizeLimitExceeded, status: http.StatusRequestEntityTooLarge, message: "Size limit exceeded"},
}

// MapServiceError maps a service error to an HTTP status code and an ErrorResponse.
func MapServiceError(err error) (int, ErrorResponse) {
	var resp ErrorResponse

	for _, m := range httpErrorMappings {
		if errors.Is(err, m.err) {
			resp.Error.Code = m.err.Error()
			resp.Error.Message = m.message

			// Extract details if available
			type detailed interface {
				Details() any
				Message() string
			}
			var d detailed
			if errors.As(err, &d) {
				details := d.Details()

				// Overwrite the default message if the error has a custom message
				message := d.Message()
				if message != "" {
					resp.Error.Message = message
				}

				// If error details is a string that looks like JSON, try to unmarshal it
				if s, ok := details.(string); ok && len(s) > 0 && (s[0] == '{' || s[0] == '[') {
					var js any
					if json.Unmarshal([]byte(s), &js) == nil {
						resp.Error.Details = js
					} else {
						resp.Error.Details = s
					}
				} else {
					resp.Error.Details = details
				}
			} else {
				resp.Error.Details = err.Error()
			}

			return m.status, resp
		}
	}

	resp.Error.Code = "INTERNAL_SERVER_ERROR"
	resp.Error.Message = "Internal server error"
	return http.StatusInternalServerError, resp
}
