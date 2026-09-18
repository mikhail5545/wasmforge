package app

import (
	"context"
	"os"

	"github.com/mikhail5545/wasmforge/internal/security/encryption"
	"github.com/mikhail5545/wasmforge/internal/security/encryption/aws_kms"
	"github.com/mikhail5545/wasmforge/internal/security/encryption/local"
	"github.com/mikhail5545/wasmforge/internal/security/encryption/onepassword"
)

func (a *App) buildMaterialEncryption(ctx context.Context) (encryption.Service, error) {
	if err := a.cfg.AuthEncryption.Validate(); err != nil {
		return nil, err
	}

	var provider encryption.KeyProvider
	var err error
	switch a.cfg.AuthEncryption.Provider {
	case "", "local":
		envName := a.cfg.AuthEncryption.MasterKeyEnvName
		if envName == "" {
			envName = "WASMFORGE_AUTH_MASTER_KEY"
		}
		provider, err = local.NewProviderFromEnv(envName, a.logger)
	case "1password":
		tokenEnv := a.cfg.AuthEncryption.OnePasswordTokenEnv
		if tokenEnv == "" {
			tokenEnv = "OP_SERVICE_ACCOUNT_TOKEN"
		}
		provider, err = onepassword.New(
			ctx,
			a.cfg.AuthEncryption.OnePasswordReference,
			os.Getenv(tokenEnv),
			a.cfg.AuthEncryption.OnePasswordIntegration,
			"",
			a.logger,
		)
	case "aws-kms":
		provider, err = aws_kms.New(
			ctx,
			a.cfg.AuthEncryption.AWSKMSRegion,
			a.cfg.AuthEncryption.AWSKMSKeyID,
			a.logger,
		)
	}
	if err != nil {
		return nil, err
	}
	return encryption.New(provider, a.logger)
}
