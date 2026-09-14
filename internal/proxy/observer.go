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

package proxy

import (
	"net/http"

	"github.com/google/uuid"
)

//go:generate mockgen -destination=../mocks/proxy/observer.go -package=proxy . RequestObserver

type RequestObserver interface {
	RouteMiddleware(routePath string) func(http.Handler) http.Handler
	OverallMiddleware() func(http.Handler) http.Handler
}

// RequestMetadata identifies the resources that own a route request. It is
// intentionally immutable: a route handler may be rebuilt while requests are
// in flight, so the metadata must stay attached to the handler that accepted
// the request.
type RequestMetadata struct {
	RouteID   uuid.UUID
	RoutePath string

	Deployments []DeploymentMetadata
}

type DeploymentMetadata struct {
	DeploymentID uuid.UUID
	AppID        uuid.UUID
	ProjectID    uuid.UUID
}

// DimensionedRequestObserver is an optional extension to RequestObserver.
// Keeping it separate preserves compatibility with observers that only need
// the legacy overall/route views.
type DimensionedRequestObserver interface {
	RequestMiddleware(metadata RequestMetadata) func(http.Handler) http.Handler
}
