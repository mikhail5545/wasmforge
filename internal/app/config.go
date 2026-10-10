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

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type (
	Config struct {
		JWKSCacheConfig       JWKSCacheConfig
		LogConfig             LogConfig
		AdminServerConfig     AdminServerConfig
		StorageConfig         StorageConfig
		StatsCollectionConfig StatsCollectionConfig

		EncryptionConfig  EncryptionConfig
		SigningConfig     SigningConfig
		AwsKmsConfig      AwsKmsConfig
		OnePasswordConfig OnePasswordConfig
		LocalConfig       LocalConfig
		S3Config          S3Config
	}

	LogConfig struct {
		Directory    string
		FileLogs     bool
		UseTimestamp bool
		FileLevel    string
		ConsoleLevel string
	}

	AdminServerConfig struct {
		Port int64
	}

	JWKSCacheConfig struct {
		// If 0, defaults to 100
		MaxEntries int
	}

	StorageConfig struct {
		Provider string
		// If not provided, will default to 100 MB
		MaxArtifactSizeBytes int64
		// If not provided, will default to 100 MB
		MaxCryptoMaterialSizeBytes int64
		// If not provided, will default to 100 MB
		MaxSizeBytes          int64
		TempBucket            string
		ArtifactsBucket       string
		CryptoMaterialsBucket string
	}

	EncryptionConfig struct {
		Provider string
	}

	StatsCollectionConfig struct {
		// If 0, defaults to 8192
		QueueSize int
		// If 0, defaults to 2 seconds
		FlushIntervalSeconds int64
		// If 0, defaults to 7 days
		RetentionDays int64
		// If 0, defaults to 300 seconds (5 minutes)
		PruneIntervalSeconds int64
		// If 0, defaults to 50000
		MaxBufferedKeys int
	}

	S3Config struct {
		AccessKey string
		SecretKey string
		Endpoint  string
		Region    string
	}

	SigningConfig struct {
		Providers []string
	}

	LocalConfig struct {
		MasterKeyEnv string
		DataRoot     string
	}

	AwsKmsConfig struct {
		Region          string
		EncryptionKeyID string
	}

	OnePasswordConfig struct {
		EncryptionMasterKeyReference string
		Integration                  string
		ServiceAccountTokenEnv       string
	}
)

func (c Config) Validate() error {
	if err := c.ValidateEncryption(); err != nil {
		return fmt.Errorf("invalid encryption configuration: %w", err)
	}

	if err := c.ValidateSigning(); err != nil {
		return fmt.Errorf("invalid signing configuration: %w", err)
	}

	if err := c.ValidateStorage(); err != nil {
		return fmt.Errorf("invalid storage configuration: %w", err)
	}

	if err := c.StatsCollectionConfig.Validate(); err != nil {
		return fmt.Errorf("invalid stats collection configuration: %w", err)
	}

	if err := c.JWKSCacheConfig.Validate(); err != nil {
		return fmt.Errorf("invalid jwks cache configuration: %w", err)
	}

	return nil
}

func (c Config) ValidateEncryption() error {
	switch c.EncryptionConfig.Provider {
	case "", EncryptionProviderLocal:
		return c.LocalConfig.ValidateForEncryption()
	case EncryptionProvider1Password:
		return c.OnePasswordConfig.Validate()
	case EncryptionProviderAwsKms:
		return c.AwsKmsConfig.ValidateForEncryption()
	default:
		return fmt.Errorf("unsupported encryption provider: %s", c.EncryptionConfig.Provider)
	}
}

func (c Config) ValidateSigning() error {
	if len(c.SigningConfig.Providers) == 0 {
		return fmt.Errorf("no signing providers configured")
	}
	for _, p := range c.SigningConfig.Providers {
		switch p {
		case SigningProviderDatabase, SigningProviderAwsKms, SigningProviderGcpKms:
			continue
		default:
			return fmt.Errorf("unsupported signing provider: %s", p)
		}
	}
	return nil
}

func (c Config) ValidateStorage() error {
	if err := c.StorageConfig.Validate(); err != nil {
		return err
	}
	switch c.StorageConfig.Provider {
	case "", StorageProviderLocalFS:
		return c.LocalConfig.ValidateForStorage()
	case StorageProviderS3:
		return c.S3Config.Validate()
	default:
		return fmt.Errorf("unsupported storage provider: %s", c.StorageConfig.Provider)
	}
}

func (c StorageConfig) Validate() error {
	if c.MaxArtifactSizeBytes < 0 {
		return fmt.Errorf("max artifact size cannot be negative")
	}
	if c.MaxCryptoMaterialSizeBytes < 0 {
		return fmt.Errorf("max crypto material size cannot be negative")
	}
	if c.MaxSizeBytes < 0 {
		return fmt.Errorf("max size cannot be negative")
	}
	if c.TempBucket == "" {
		return fmt.Errorf("temp bucket cannot be empty")
	}
	if c.ArtifactsBucket == "" {
		return fmt.Errorf("artifacts bucket cannot be empty")
	}
	if c.CryptoMaterialsBucket == "" {
		return fmt.Errorf("crypto materials bucket cannot be empty")
	}
	return nil
}

func (c S3Config) Validate() error {
	if (c.AccessKey != "" && c.SecretKey == "") ||
		(c.AccessKey == "" && c.SecretKey != "") {
		return fmt.Errorf("s3 config requires both access key and secret key")
	}
	return nil
}

func (c LocalConfig) ValidateForEncryption() error {
	keyEnvName := c.MasterKeyEnv
	if keyEnvName == "" {
		keyEnvName = defaultMasterKeyEnv
	}
	if _, ok := lookupNonEmptyEnv(keyEnvName); !ok {
		return fmt.Errorf("missing local encryption master key env variable: %s", keyEnvName)
	}
	return nil
}

func (c LocalConfig) ValidateForStorage() error {
	if len(c.DataRoot) > 0 {
		if strings.TrimSpace(c.DataRoot) == "" {
			return fmt.Errorf("local storage data root cannot be empty or whitespace")
		}
		if !filepath.IsAbs(c.DataRoot) {
			return fmt.Errorf("local storage data root must be an absolute path: %s", c.DataRoot)
		}
	}
	return nil
}

func (c OnePasswordConfig) Validate() error {
	tokenEnvName := c.ServiceAccountTokenEnv
	if c.ServiceAccountTokenEnv == "" {
		tokenEnvName = defaultOnePasswordServiceAccountTokenEnv
	}
	if _, ok := lookupNonEmptyEnv(tokenEnvName); !ok {
		return fmt.Errorf("missing 1password service account token env variable: %s", tokenEnvName)
	}
	if c.EncryptionMasterKeyReference == "" {
		return fmt.Errorf("missing 1password secret reference for encryption master key")
	}
	return nil
}

func (c AwsKmsConfig) ValidateForEncryption() error {
	if c.EncryptionKeyID == "" {
		return fmt.Errorf("missing AWS KMS encryption key ID")
	}
	return nil
}

func (c StatsCollectionConfig) Validate() error {
	if c.QueueSize < 0 {
		return fmt.Errorf("stats collection queue size cannot be negative")
	}
	if c.FlushIntervalSeconds < 0 {
		return fmt.Errorf("stats collection flush interval cannot be negative")
	}
	if c.RetentionDays < 0 {
		return fmt.Errorf("stats collection retention days cannot be negative")
	}
	if c.PruneIntervalSeconds < 0 {
		return fmt.Errorf("stats collection prune interval cannot be negative")
	}
	if c.MaxBufferedKeys < 0 {
		return fmt.Errorf("stats collection max buffered keys cannot be negative")
	}
	return nil
}

func (c JWKSCacheConfig) Validate() error {
	if c.MaxEntries < 0 {
		return fmt.Errorf("jwks cache max entries cannot be negative")
	}
	return nil
}

func lookupNonEmptyEnv(name string) (string, bool) {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return "", false
	}
	return value, true
}
