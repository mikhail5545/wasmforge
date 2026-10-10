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

const (
	SigningProviderGcpKms   = "gcp-kms"
	SigningProviderAwsKms   = "aws-kms"
	SigningProviderDatabase = "database"

	EncryptionProviderLocal     = "local"
	EncryptionProvider1Password = "1password"
	EncryptionProviderAwsKms    = "aws-kms"

	StorageProviderLocalFS = "local"
	StorageProviderS3      = "s3"
)

const (
	defaultMaxSizeBytes                      int64 = 100 << 20 // 100 MB
	defaultJWKSCacheEntries                        = 100
	defaultStorageDir                              = ".storage"
	defaultMasterKeyEnv                            = "WASMFORGE_ENCRYPTION_MASTER_KEY"
	defaultOnePasswordIntegration                  = "wasmforge"
	defaultOnePasswordServiceAccountTokenEnv       = "OP_SERVICE_ACCOUNT_TOKEN"
)
