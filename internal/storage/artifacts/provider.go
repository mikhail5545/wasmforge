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

package artifacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
	"go.uber.org/zap"
)

type (
	// LoadOptions loads an artifact by provided identifier.
	// Must specify one of the following identifiers, otherwise validation will fail:
	//
	//	- ID
	// 	- Key
	LoadOptions struct {
		ID  *uuid.UUID
		Key *string
	}

	LoadedArtifactObject struct {
		R              io.ReadCloser
		ArtifactObject ObjectInfo
		Ref            core.ObjectRef
	}

	ProviderParams struct {
		Uow         uow.UnitOfWork
		Transactor  uow.Transactor
		ObjectStore core.ObjectStore
	}
)

// Provider provides methods to load artifacts from the object store.
// It uses artifact repository to get artifact metadata and object store to get artifact content.
// It is used by the runtime engine to load artifacts for execution.
type Provider interface {
	LoadArtifact(ctx context.Context, options LoadOptions) (LoadedArtifactObject, error)
	LoadArtifacts(ctx context.Context, appID, projectID *uuid.UUID, ids uuid.UUIDs) ([]LoadedArtifactObject, error)
}

type provider struct {
	uow         uow.UnitOfWork
	transactor  uow.Transactor
	objectStore core.ObjectStore
	logger      *zap.Logger
}

func NewProvider(params ProviderParams, logger *zap.Logger) (Provider, error) {
	if params.Uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if params.Transactor == nil {
		return nil, fmt.Errorf("transactor is required")
	}
	if params.ObjectStore == nil {
		return nil, fmt.Errorf("object store is required")
	}
	return &provider{
		uow:         params.Uow,
		transactor:  params.Transactor,
		objectStore: params.ObjectStore,
		logger:      logger.Named("storage-artefact-provider"),
	}, nil
}

func (p *provider) LoadArtifact(ctx context.Context, options LoadOptions) (LoadedArtifactObject, error) {
	if err := options.Validate(); err != nil {
		return LoadedArtifactObject{}, fmt.Errorf("invalid options: %w", err)
	}

	object, err := p.getArtifact(ctx, options)
	if err != nil {
		return LoadedArtifactObject{}, err
	}

	ref := core.ObjectRef{
		Bucket: core.BucketArtifacts,
	}
	if options.Key != nil {
		ref.Key = *options.Key
	} else {
		ref.Key = object.Key
	}

	r, _, err := p.objectStore.Get(ctx, ref)
	if err != nil {
		p.logger.Error("failed to get artifact from object store", zap.Error(err), zap.Any("object_ref", ref))
		return LoadedArtifactObject{}, fmt.Errorf("failed to get artifact from object store: %w", err)
	}

	var metadata Metadata
	if err := json.Unmarshal(object.Metadata, &metadata); err != nil {
		return LoadedArtifactObject{}, fmt.Errorf("failed to unmarshal artifact metadata: %w", err)
	}

	return LoadedArtifactObject{
		ArtifactObject: ObjectInfo{
			ID:              object.ID,
			ProjectID:       object.ProjectID,
			Name:            object.Name,
			Status:          object.Status,
			SizeBytes:       object.SizeBytes,
			Sha256:          object.Sha256,
			StorageProvider: object.StorageProvider,
			Metadata:        metadata,
		},
		Ref: ref,
		R:   r,
	}, nil
}

func (p *provider) LoadArtifacts(ctx context.Context, appID, projectID *uuid.UUID, ids uuid.UUIDs) ([]LoadedArtifactObject, error) {
	if appID == nil && projectID == nil && len(ids) == 0 {
		return nil, fmt.Errorf("at least one of appID, projectID or ids must be provided")
	}

	objects, err := p.uow.Objects().UnpaginatedList(ctx, objectrepo.WithIDs(ids...))
	if err != nil {
		p.logger.Error("failed to get artifacts from object repository", zap.Error(err))
		return nil, fmt.Errorf("failed to get artifacts from object repository: %w", err)
	}
	if len(objects) == 0 {
		return nil, nil
	}

	loaded := make([]LoadedArtifactObject, 0, len(objects))
	for _, obj := range objects {
		ref := core.ObjectRef{
			Bucket: core.BucketArtifacts,
			Key:    obj.Key,
		}
		r, _, err := p.objectStore.Get(ctx, ref)
		if err != nil {
			p.logger.Error("failed to get artifact from object store", zap.Error(err), zap.Any("object_ref", ref))
			continue
		}
		var metadata Metadata
		if err := json.Unmarshal(obj.Metadata, &metadata); err != nil {
			p.logger.Error("failed to unmarshal artifact metadata", zap.Error(err))
			continue
		}
		loaded = append(loaded, LoadedArtifactObject{
			ArtifactObject: ObjectInfo{
				ID:              obj.ID,
				ProjectID:       obj.ProjectID,
				Name:            obj.Name,
				Status:          obj.Status,
				SizeBytes:       obj.SizeBytes,
				Sha256:          obj.Sha256,
				Metadata:        metadata,
				StorageProvider: obj.StorageProvider,
			},
			Ref: ref,
			R:   r,
		})
	}
	return loaded, nil
}

func (p *provider) getArtifact(ctx context.Context, options LoadOptions) (*objectmodel.ArtifactObject, error) {
	var filterOpt []objectrepo.FilterOption
	if options.ID != nil {
		filterOpt = append(filterOpt, objectrepo.WithIDs(*options.ID))
	} else if options.Key != nil {
		filterOpt = append(filterOpt, objectrepo.WithKeys(*options.Key))
	}
	artifact, err := p.uow.Objects().Get(ctx, filterOpt...)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, core.NewObjectNotFoundError("Artifact not found.")
		}
		p.logger.Error("failed to get artifact", zap.Error(err))
		return nil, fmt.Errorf("failed to get artifact: %w", err)
	}
	return artifact, nil
}

func (opt LoadOptions) Validate() error {
	return validation.ValidateStruct(&opt,
		validation.Field(&opt.ID, validation.By(validationutil.IsValidUUIDv7), validation.When(
			opt.Key == nil, validation.Required,
		)),
		validation.Field(&opt.Key, validation.When(
			opt.ID == nil, validation.Required,
		)),
	)
}
