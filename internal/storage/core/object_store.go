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

package core

import (
	"context"
	"io"
)

type Provider string
type BucketType string
type ObjectType string

const (
	ProviderLocalFS Provider = "local_fs"
	ProviderS3      Provider = "s3"

	BucketTemp            BucketType = "tmp"
	BucketArtifacts       BucketType = "artifacts"
	BucketCryptoMaterials BucketType = "crypto_materials"

	ObjectArtifact       ObjectType = "artifact"
	ObjectCryptoMaterial ObjectType = "crypto_material"
)

type PutObjectData struct {
	Ref               ObjectRef
	SizeBytes         int64
	ChecksumSHA256Hex string
	R                 io.Reader
}

type ObjectStore interface {
	Kind() Provider
	Put(ctx context.Context, data PutObjectData) (ObjectInfo, error)
	Get(ctx context.Context, ref ObjectRef) (io.ReadCloser, ObjectInfo, error)
	Delete(ctx context.Context, ref ObjectRef) error
	Exists(ctx context.Context, ref ObjectRef) (bool, error)
}

func (p Provider) String() string {
	return string(p)
}

func (t BucketType) String() string {
	return string(t)
}
