/*
 * Copyright (c) 2026. Mikhail Kulik.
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

package token

import "errors"

var (
	ErrTokenMalformed      = errors.New("token malformed")
	ErrTokenExpired        = errors.New("token expired")
	ErrTokenNotValidYet    = errors.New("token is not valid yet")
	ErrTokenInvalid        = errors.New("token invalid")
	ErrInvalidSignature    = errors.New("invalid token signature")
	ErrAlgorithmNotAllowed = errors.New("token algorithm is not allowed")
	ErrKeyResolution       = errors.New("key resolution failed")
	ErrInvalidIssuer       = errors.New("invalid token issuer")
	ErrInvalidAudience     = errors.New("invalid token audience")
	ErrMissingClaim        = errors.New("required claim is missing")
	ErrInvalidTenantID     = errors.New("invalid tenant ID")
)
