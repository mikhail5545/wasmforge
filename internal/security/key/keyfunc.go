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

package key

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/MicahParks/jwkset"
	"github.com/MicahParks/keyfunc/v3"
	lru "github.com/hashicorp/golang-lru/v2"
	"go.uber.org/zap"
	"golang.org/x/time/rate"
)

type CachedKeyFunc struct {
	Kf keyfunc.Keyfunc
	// Used to tear down background goroutines when the keyfunc is no longer needed.
	CancelFunc context.CancelFunc
}

type JWKSCache struct {
	cache  *lru.Cache[string, *CachedKeyFunc]
	client *http.Client
	logger *zap.Logger
}

func NewJWKSCache(maxEntries int, logger *zap.Logger) (*JWKSCache, error) {
	onEvicted := func(key string, value *CachedKeyFunc) {
		if value != nil && value.CancelFunc != nil {
			// fully terminate background refresh goroutine when the keyfunc is evicted from the cache
			value.CancelFunc()
		}
	}

	cache, err := lru.NewWithEvict[string, *CachedKeyFunc](maxEntries, onEvicted)
	if err != nil {
		return nil, fmt.Errorf("failed to create JWKS cache: %w", err)
	}

	return &JWKSCache{
		cache:  cache,
		client: NewSSRFProtectedClient(),
		logger: logger.Named("jwks-cache"),
	}, nil
}

// GetOrCreate retrieves a cached keyfunc for the given JWKS URL or creates a new one if it doesn't exist.
func (c *JWKSCache) GetOrCreate(jwksUrl string) (keyfunc.Keyfunc, error) {
	if cached, exists := c.cache.Get(jwksUrl); exists {
		return cached.Kf, nil
	}

	background, cancel := context.WithCancel(context.Background())

	storageOptions := jwkset.HTTPClientStorageOptions{
		Client:          c.client,
		Ctx:             background,
		RefreshInterval: 1 * time.Hour,
		HTTPTimeout:     time.Second * 5,
		RefreshErrorHandler: func(ctx context.Context, err error) {
			c.logger.Error("Dynamic JWKS refresh error", zap.String("jwks_url", jwksUrl), zap.Error(err))
		},
	}

	individualStorage, err := jwkset.NewStorageFromHTTP(jwksUrl, storageOptions)
	if err != nil {
		cancel()
		c.logger.Error("Failed to create JWKS storage", zap.String("jwks_url", jwksUrl), zap.Error(err))
		return nil, fmt.Errorf("failed to create JWKS storage: %w", err)
	}

	// Limit on-demand cache misses to 1 refresh every 5 minutes, with a burst of 2 requests.
	unknownKIDLimiter := rate.NewLimiter(rate.Every(5*time.Minute), 2)

	clientOptions := jwkset.HTTPClientOptions{
		HTTPURLs: map[string]jwkset.Storage{
			jwksUrl: individualStorage,
		},
		PrioritizeHTTP:    true,
		RateLimitWaitMax:  time.Second * 10,
		RefreshUnknownKID: unknownKIDLimiter,
	}

	jwkSetClient, err := jwkset.NewHTTPClient(clientOptions)
	if err != nil {
		cancel()
		c.logger.Error("Failed to create JWKS client", zap.String("jwks_url", jwksUrl), zap.Error(err))
		return nil, fmt.Errorf("failed to create JWKS client: %w", err)
	}

	kf, err := keyfunc.New(keyfunc.Options{
		Ctx:     background,
		Storage: jwkSetClient,
	})
	if err != nil {
		cancel()
		c.logger.Error("Failed to mount keyfunc wrapper", zap.String("jwks_url", jwksUrl), zap.Error(err))
		return nil, fmt.Errorf("failed to mount keyfunc wrapper: %w", err)
	}

	c.cache.Add(jwksUrl, &CachedKeyFunc{
		Kf:         kf,
		CancelFunc: cancel,
	})

	return kf, nil
}

// Teardown stops the background refresh goroutine for the
// given JWKS URL and removes it from the cache.
func (c *JWKSCache) Teardown(jwksUrl string) {
	if peeked, exists := c.cache.Peek(jwksUrl); exists {
		if peeked != nil && peeked.CancelFunc != nil {
			peeked.CancelFunc()
		}
		c.cache.Remove(jwksUrl)
	}
}
