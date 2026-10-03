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
	"fmt"
	"path"
	"path/filepath"

	"github.com/google/uuid"
)

type (
	ObjectRef struct {
		Bucket BucketType
		Key    string
	}

	ObjectInfo struct {
		Ref       ObjectRef
		SizeBytes int64
		Checksum  string
	}
)

type BuildKeyParams struct {
	ObjectType ObjectType
	ProjectID  uuid.UUID
	ObjectID   uuid.UUID
	Encrypted  bool
	Extension  string
}

func BuildKey(params BuildKeyParams) (string, error) {
	if params.ProjectID == uuid.Nil {
		return "", fmt.Errorf("projectID cannot be nil")
	}
	if params.ObjectID == uuid.Nil {
		return "", fmt.Errorf("objectID cannot be nil")
	}

	switch params.ObjectType {
	case ObjectArtifact:
		return buildArtifactKey(params.ProjectID, params.ObjectID), nil
	case ObjectCryptoMaterial:
		return buildCryptoMaterialEntryKey(params.ProjectID, params.ObjectID, params.Encrypted, params.Extension), nil
	default:
		return "", fmt.Errorf("unsupported object type: %s", params.ObjectType)
	}
}

func buildArtifactKey(projectID, objectID uuid.UUID) string {
	return path.Join(
		"artifacts",
		projectID.String(),
		objectID.String()+".wasm",
	)
}

func buildCryptoMaterialEntryKey(projectID, objectID uuid.UUID, encrypted bool, extension string) string {
	if extension == "" {
		extension = ".pem"
	}
	var filename string
	if encrypted {
		filename = fmt.Sprintf("%s.%s.enc", objectID.String(), extension)
	} else {
		filename = fmt.Sprintf("%s.%s", objectID.String(), extension)
	}
	return path.Join(
		"crypto_materials",
		projectID.String(),
		filename,
	)
}

func BuildTempKey() (string, error) {
	randID, err := uuid.NewRandom()
	if err != nil {
		return "", fmt.Errorf("failed to generate random ID: %w", err)
	}
	return filepath.Join(
		"tmp",
		randID.String()+".tmp",
	), nil
}
