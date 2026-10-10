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

package revision

import (
	"context"
	"errors"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	revisionrepo "github.com/mikhail5545/wasmforge/internal/database/deployment/revision"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	inerrors "github.com/mikhail5545/wasmforge/internal/errors"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	"go.uber.org/zap"
)

type Service struct {
	uow    uow.UnitOfWork
	logger *zap.Logger
}

func New(uow uow.UnitOfWork, logger *zap.Logger) (*Service, error) {
	if uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if logger == nil {
		return nil, fmt.Errorf("logger is required")
	}
	return &Service{
		uow:    uow,
		logger: logger.Named("deployment-revision-service"),
	}, nil
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*revisionmodel.DeploymentRevision, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	revision, err := s.uow.DeploymentRevisions().Get(ctx, revisionrepo.WithIDs(cmd.ID), revisionrepo.WithDeploymentIDs(cmd.DeploymentID))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Deployment revision not found.")
		}
		s.logger.Error("failed to get deployment revision", zap.Error(err), zap.String("revision_id", cmd.ID.String()))
		return nil, fmt.Errorf("failed to get deployment revision: %w", err)
	}
	return revision, nil
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]*revisionmodel.DeploymentRevision, string, error) {
	if err := cmd.Validate(); err != nil {
		return nil, "", inerrors.NewValidationError("", err)
	}

	revisions, nextPageToken, err := s.uow.DeploymentRevisions().List(ctx,
		revisionrepo.WithIDs(cmd.IDs...),
		revisionrepo.WithDeploymentIDs(cmd.DeploymentID),
		revisionrepo.WithNumbers(cmd.Numbers...),
		revisionrepo.WithActions(cmd.Actions...),
		revisionrepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
		revisionrepo.WithPagination(cmd.PageSize, cmd.PageToken),
	)
	if err != nil {
		s.logger.Error("failed to list deployment revisions", zap.Error(err))
		return nil, "", fmt.Errorf("failed to list deployment revisions: %w", err)
	}
	return revisions, nextPageToken, nil
}
