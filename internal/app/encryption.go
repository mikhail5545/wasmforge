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
	"os"
	"strings"

	"github.com/mikhail5545/wasmforge/internal/security/encryption"
	"github.com/mikhail5545/wasmforge/internal/security/encryption/aws_kms"
	"github.com/mikhail5545/wasmforge/internal/security/encryption/local"
	"github.com/mikhail5545/wasmforge/internal/security/encryption/onepassword"
	"go.uber.org/zap"
)

func (a *App) setupEncryption(ctx context.Context, cfg Config) (encryption.Service, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	var provider encryption.KeyProvider
	var err error
	switch cfg.EncryptionConfig.Provider {
	case "", EncryptionProviderLocal:
		if strings.TrimSpace(cfg.LocalConfig.MasterKeyEnv) == "" {
			cfg.LocalConfig.MasterKeyEnv = defaultMasterKeyEnv
		}
		provider, err = local.NewProviderFromEnv(cfg.LocalConfig.MasterKeyEnv, a.logger)
	case EncryptionProvider1Password:
		if strings.TrimSpace(cfg.OnePasswordConfig.ServiceAccountTokenEnv) == "" {
			cfg.OnePasswordConfig.ServiceAccountTokenEnv = defaultOnePasswordServiceAccountTokenEnv
		}
		if strings.TrimSpace(cfg.OnePasswordConfig.Integration) == "" {
			cfg.OnePasswordConfig.Integration = defaultOnePasswordIntegration
		}
		provider, err = onepassword.New(
			ctx,
			a.cfg.OnePasswordConfig.EncryptionMasterKeyReference,
			os.Getenv(cfg.OnePasswordConfig.ServiceAccountTokenEnv),
			a.cfg.OnePasswordConfig.Integration,
			"",
			a.logger,
		)
	case EncryptionProviderAwsKms:
		provider, err = aws_kms.New(
			ctx,
			a.cfg.AwsKmsConfig.Region,
			a.cfg.AwsKmsConfig.EncryptionKeyID,
			a.logger,
		)
	default:
		return nil, fmt.Errorf("unsupported encryption provider: %s", cfg.EncryptionConfig.Provider)
	}
	if err != nil {
		a.logger.Error("failed to create encryption provider", zap.Error(err))
		return nil, fmt.Errorf("failed to create encryption provider: %w", err)
	}

	service, err := encryption.New(provider, a.logger)
	if err != nil {
		a.logger.Error("failed to create encryption service", zap.Error(err))
		return nil, fmt.Errorf("failed to create encryption service: %w", err)
	}
	return service, nil
}
