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

package app

import (
	"context"
	"fmt"

	gcpkms "cloud.google.com/go/kms/apiv1"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/mikhail5545/wasmforge/internal/security/key"
	"github.com/mikhail5545/wasmforge/internal/security/signing"
	"github.com/mikhail5545/wasmforge/internal/security/token"
	"go.uber.org/zap"
)

type tokenComponents struct {
	validator        token.Validator
	issuer           token.Issuer
	signingProviders map[string]signing.SignerProvider
	// used for gcp kms signing provider, to close the client when the app shuts down
	gcpKeyManagementClient *gcpkms.KeyManagementClient
}

func (a *App) setupTokenComponents(ctx context.Context, cfg Config) (tokenComponents, error) {
	configuredValidationBackends := make(map[string]struct{})
	configuredSigningBackends := make(map[string]struct{})

	keyManager, err := key.NewManager(a.storage.materialProvider, a.logger)
	if err != nil {
		a.logger.Error("failed to initialize key manager", zap.Error(err))
		return tokenComponents{}, fmt.Errorf("failed to initialize key manager: %w", err)
	}

	if cfg.JWKSCacheConfig.MaxEntries <= 0 {
		cfg.JWKSCacheConfig.MaxEntries = defaultJWKSCacheEntries
	}
	jwksCache, err := key.NewJWKSCache(cfg.JWKSCacheConfig.MaxEntries, a.logger)
	if err != nil {
		a.logger.Error("failed to initialize JWKS cache", zap.Error(err))
		return tokenComponents{}, fmt.Errorf("failed to initialize JWKS cache: %w", err)
	}

	validator, err := token.NewValidator(keyManager, jwksCache, a.logger)
	if err != nil {
		a.logger.Error("failed to initialize token validator", zap.Error(err))
		return tokenComponents{}, fmt.Errorf("failed to initialize token validator: %w", err)
	}
	// right now both backends are always configured
	configuredValidationBackends["database"] = struct{}{}
	configuredValidationBackends["jwks"] = struct{}{}

	components := tokenComponents{
		validator:        validator,
		signingProviders: make(map[string]signing.SignerProvider),
	}
	for _, p := range cfg.SigningConfig.Providers {
		if _, exists := components.signingProviders[p]; exists {
			a.logger.Error("duplicate signing provider", zap.String("provider", p))
			return tokenComponents{}, fmt.Errorf("duplicate signing provider: %s", p)
		}

		var provider signing.SignerProvider
		var err error
		switch p {
		case SigningProviderDatabase:
			provider, err = signing.NewDatabaseProvider(keyManager)
		case SigningProviderGcpKms:
			components.gcpKeyManagementClient, err = gcpkms.NewKeyManagementClient(ctx)
			if err != nil {
				a.logger.Error("failed to initialize AWS KMS client", zap.Error(err))
				return tokenComponents{}, fmt.Errorf("failed to initialize AWS KMS client: %w", err)
			}
			provider, err = signing.NewGCPProvider(components.gcpKeyManagementClient)
		case SigningProviderAwsKms:
			awsCfg, err := config.LoadDefaultConfig(ctx)
			if err != nil {
				a.logger.Error("failed to load AWS configuration", zap.Error(err))
				return tokenComponents{}, fmt.Errorf("failed to load AWS configuration: %w", err)
			}
			client := kms.NewFromConfig(awsCfg)
			provider, err = signing.NewAWSProvider(client)
		default:
			a.logger.Error("unsupported signing provider", zap.String("provider", p))
			return tokenComponents{}, fmt.Errorf("unsupported signing provider: %s", p)
		}
		if err != nil {
			a.logger.Error("failed to initialize signing provider", zap.String("provider", p), zap.Error(err))
			return tokenComponents{}, fmt.Errorf("failed to initialize signing provider %s: %w", p, err)
		}
		components.signingProviders[p] = provider
		configuredSigningBackends[p] = struct{}{}
	}

	issuer, err := token.NewIssuer(components.signingProviders, a.logger)
	if err != nil {
		a.logger.Error("failed to initialize token issuer", zap.Error(err))
		return tokenComponents{}, fmt.Errorf("failed to initialize token issuer: %w", err)
	}
	components.issuer = issuer

	if err := a.services.routeAuthSvc.SetConfiguredAuthValidationBackends(configuredValidationBackends); err != nil {
		a.logger.Error("failed to set configured auth validation backends", zap.Error(err))
		return tokenComponents{}, fmt.Errorf("failed to set configured auth validation backends: %w", err)
	}

	if err := a.services.routeAuthSvc.SetConfiguredAuthIssuanceBackends(configuredSigningBackends); err != nil {
		a.logger.Error("failed to set configured auth issuance backends", zap.Error(err))
		return tokenComponents{}, fmt.Errorf("failed to set configured auth issuance backends: %w", err)
	}

	return components, nil
}
