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

package core

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type (
	contextKey struct{}

	Context struct {
		Request  *RequestContext
		Response *ResponseContext
		Auth     *AuthContext

		RouteID uuid.UUID
	}

	RequestContext struct {
		Path     string
		RawQuery string

		Method string

		Body   []byte
		Header http.Header
	}

	ResponseContext struct {
		StatusCode int
		Body       []byte
		Header     map[string][]string
	}

	AuthContext struct {
		IsAuthenticated bool
		Subject         string
		Token           *TokenContext
		Policy          *AuthPolicyContext
		ErrorCode       string
	}

	TokenContext struct {
		KeyID     string
		Algorithm string
		Issuer    string
		Audience  []string
		Claims    map[string]any
		ExpiresAt time.Time
		IssuedAt  time.Time
		NotBefore time.Time
	}

	AuthPolicyContext struct {
		Enabled           bool
		ValidateTokens    bool
		IssueTokens       bool
		ExpectedAudiences []string
		// AudienceMatchingStrategy defines how to match the audience claim in the token with the expected audiences.
		// It must correspond to values, defined in the [route.AudienceMatchingStrategy] enum:
		//
		//  - "exact" - requires that the token audiences match exactly the expected audiences (order does not matter).
		//  - "subset" - requires that the token audiences are a subset of the expected audiences.
		//  - "superset" - requires that the token audiences are a superset of the expected audiences.
		//  - "any" - requires that the token audiences contain at least one of the expected audiences.
		AudienceMatchingStrategy string
		ExpectedIssuer           string
	}
)

func WithContext(ctx context.Context, c *Context) context.Context {
	return context.WithValue(ctx, contextKey{}, c)
}

func FromContext(ctx context.Context) (*Context, bool) {
	c, ok := ctx.Value(contextKey{}).(*Context)
	return c, ok
}
