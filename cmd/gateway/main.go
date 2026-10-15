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

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/mikhail5545/wasmforge/internal/app"
	"github.com/spf13/pflag"
)

func main() {
	ctx := context.Background()

	cfg := parseArgs()

	_, _ = fmt.Print(banner)

	application, err := app.New(cfg)
	if err != nil {
		fmt.Printf("failed to create app: %v", err)
		os.Exit(1)
	}
	defer func(application *app.App, ctx context.Context) {
		err := application.Cleanup(ctx)
		if err != nil {
			fmt.Printf("failed to cleanup app: %v", err)
		}
	}(application, ctx)

	if err := application.Init(ctx); err != nil {
		fmt.Printf("failed to initialize app: %v", err)
		os.Exit(1)
	}

	if err := application.Start(ctx); err != nil {
		fmt.Printf("app stopped with error: %v", err)
		os.Exit(1)
	}
}

func parseArgs() app.Config {
	cfg := app.Config{}

	help := pflag.BoolP("help", "h", false, "Show this help message")

	pflag.Int64VarP(&cfg.AdminServerConfig.Port, "admin-port", "a", 8080, "Port for the admin server")
	pflag.BoolVar(&cfg.LogConfig.FileLogs, "log-files", true, "Enable logging to files")
	pflag.StringVarP(&cfg.LogConfig.Directory, "logs-dir", "l", "./logs", "Directory for log files")
	pflag.BoolVarP(&cfg.LogConfig.UseTimestamp, "use-timestamps", "t", true, "Use timestamps in logs filenames")
	pflag.StringVarP(&cfg.LogConfig.FileLevel, "file-log-level", "f", "info", "Case-insensitive log level for file output (debug, info, warn, error)")
	pflag.StringVarP(&cfg.LogConfig.ConsoleLevel, "console-log-level", "s", "debug", "Case-insensitive log level for console output (debug, info, warn, error)")

	pflag.StringVar(&cfg.StorageConfig.Provider, "storage-provider", app.StorageProviderLocalFS, "Storage provider to use (local, s3)")
	pflag.Int64Var(&cfg.StorageConfig.MaxArtifactSizeBytes, "max-artifact-size", 100*1024*1024, "Maximum size of artifacts in bytes")
	pflag.Int64Var(&cfg.StorageConfig.MaxCryptoMaterialSizeBytes, "max-crypto-material-size", 100*1024*1024, "Maximum size of cryptographic materials in bytes")
	pflag.Int64Var(&cfg.StorageConfig.MaxSizeBytes, "max-size", 100*1024*1024, "Maximum size of storage in bytes")
	pflag.StringVar(&cfg.StorageConfig.TempBucket, "temp-bucket", "", "Temporary bucket for storage")
	pflag.StringVar(&cfg.StorageConfig.ArtifactsBucket, "artifacts-bucket", "", "Bucket for artifacts")
	pflag.StringVar(&cfg.StorageConfig.CryptoMaterialsBucket, "crypto-materials-bucket", "", "Bucket for cryptographic materials")

	pflag.StringVar(&cfg.LocalConfig.DataRoot, "local-data-root", "", "Root directory for local storage (must be an absolute path), if not provided, will be resolved dynamically based on the executable location")
	pflag.StringVar(&cfg.LocalConfig.MasterKeyEnv, "local-master-key-env", "WASMFORGE_ENCRYPTION_MASTER_KEY", "Environment variable name for the local encryption master key.")

	pflag.StringVar(&cfg.S3Config.Endpoint, "s3-endpoint", "", "optional S3 endpoint URL override (e.g., https://s3.amazonaws.com)")
	pflag.StringVar(&cfg.S3Config.Region, "s3-region", "", "optional S3 region override (e.g., us-east-1)")
	pflag.StringVar(&cfg.S3Config.AccessKey, "s3-access-key", "", "optional S3 access key")
	pflag.StringVar(&cfg.S3Config.SecretKey, "s3-secret-key", "", "optional S3 secret key")

	pflag.StringVarP(&cfg.EncryptionConfig.Provider, "encryption-provider", "e", app.EncryptionProviderLocal, "Encryption provider to use (local, 1password, aws_kms)")

	pflag.StringVar(&cfg.OnePasswordConfig.ServiceAccountTokenEnv, "1password-service-account-token-env", "OP_SERVICE_ACCOUNT_TOKEN", "Environment variable name for the 1Password service account token.")
	pflag.StringVar(&cfg.OnePasswordConfig.Integration, "1password-integration", "wasmforge", "1Password integration name")
	pflag.StringVar(&cfg.OnePasswordConfig.EncryptionMasterKeyReference, "1password-master-key-reference", "", "1Password reference for the encryption master key (e.g., op://vault/item/field)")

	pflag.StringVar(&cfg.AwsKmsConfig.Region, "aws-kms-region", "", "optional AWS KMS region override (e.g., us-east-1)")
	pflag.StringVar(&cfg.AwsKmsConfig.EncryptionKeyID, "aws-kms-key-id", "", "AWS KMS encryption key ID or ARN (required for AWS KMS encryption provider)")

	pflag.IntVar(&cfg.JWKSCacheConfig.MaxEntries, "jwks-cache-max-entries", 100, "Maximum number of entries in the JWKS cache")

	pflag.StringSliceVar(&cfg.SigningConfig.Providers, "signing-providers", []string{"database"}, "Comma-separated list of signing providers to use (local, gcp_kms, aws_kms)")

	pflag.IntVar(&cfg.StatsCollectionConfig.QueueSize, "stats-queue-size", 8192, "Maximum size of the stats collection queue")
	pflag.Int64Var(&cfg.StatsCollectionConfig.FlushIntervalSeconds, "stats-flush-interval", 2, "Interval in seconds to flush stats to the database")
	pflag.Int64Var(&cfg.StatsCollectionConfig.RetentionDays, "stats-retention-days", 7, "Number of days to retain stats in the database")
	pflag.Int64Var(&cfg.StatsCollectionConfig.PruneIntervalSeconds, "stats-prune-interval", 300, "Interval in seconds to prune old stats from the database")
	pflag.IntVar(&cfg.StatsCollectionConfig.MaxBufferedKeys, "stats-max-buffered-keys", 50_000, "Maximum number of unique keys to buffer in memory before flushing to the database")

	pflag.Parse()
	if *help {
		pflag.PrintDefaults()
		os.Exit(0)
	}

	return cfg
}

const banner = `
	$$\      $$\                                   $$$$$$$$\                                      
	$$ | $\  $$ |                                  $$  _____|                                     
	$$ |$$$\ $$ | $$$$$$\   $$$$$$$\ $$$$$$\$$$$\  $$ |    $$$$$$\   $$$$$$\   $$$$$$\   $$$$$$\  
	$$ $$ $$\$$ | \____$$\ $$  _____|$$  _$$  _$$\ $$$$$\ $$  __$$\ $$  __$$\ $$  __$$\ $$  __$$\ 
	$$$$  _$$$$ | $$$$$$$ |\$$$$$$\  $$ / $$ / $$ |$$  __|$$ /  $$ |$$ |  \__|$$ /  $$ |$$$$$$$$ |
	$$$  / \$$$ |$$  __$$ | \____$$\ $$ | $$ | $$ |$$ |   $$ |  $$ |$$ |      $$ |  $$ |$$   ____|
	$$  /   \$$ |\$$$$$$$ |$$$$$$$  |$$ | $$ | $$ |$$ |   \$$$$$$  |$$ |      \$$$$$$$ |\$$$$$$$\ 
	\__/     \__| \_______|\_______/ \__| \__| \__|\__|    \______/ \__|       \____$$ | \_______|
	                                                                          $$\   $$ |          
	                                                                          \$$$$$$  |          
	                                                                           \______/          
`
