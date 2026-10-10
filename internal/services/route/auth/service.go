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

package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	inerrors "github.com/mikhail5545/wasmforge/internal/errors"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"go.uber.org/zap"
)

type Service struct {
	uow                              uow.UnitOfWork
	transactor                       uow.Transactor
	rebuilder                        proxy.Rebuilder
	configuredAuthIssuanceBackends   map[routemodel.AuthIssuanceBackend]struct{}
	configuredAuthValidationBackends map[routemodel.AuthValidationBackend]struct{}
	logger                           *zap.Logger
}

type ServiceParams struct {
	Uow                              uow.UnitOfWork
	Transactor                       uow.Transactor
	Rebuilder                        proxy.Rebuilder
	ConfiguredAuthIssuanceBackends   map[routemodel.AuthIssuanceBackend]struct{}
	ConfiguredAuthValidationBackends map[routemodel.AuthValidationBackend]struct{}
}

func (s *Service) SetRebuilder(rebuilder proxy.Rebuilder) {
	s.rebuilder = rebuilder
}

func (s *Service) SetConfiguredAuthIssuanceBackends(backends map[string]struct{}) error {
	s.configuredAuthIssuanceBackends = make(map[routemodel.AuthIssuanceBackend]struct{})
	for backend := range backends {
		switch backend {
		case routemodel.AuthIssuanceBackendDatabase.String():
			s.configuredAuthIssuanceBackends[routemodel.AuthIssuanceBackendDatabase] = struct{}{}
		case routemodel.AuthIssuanceBackendAWSKMS.String():
			s.configuredAuthIssuanceBackends[routemodel.AuthIssuanceBackendAWSKMS] = struct{}{}
		case routemodel.AuthIssuanceBackendGCPKMS.String():
			s.configuredAuthIssuanceBackends[routemodel.AuthIssuanceBackendGCPKMS] = struct{}{}
		default:
			s.logger.Warn("Unknown auth issuance backend configured", zap.String("backend", backend))
			return fmt.Errorf("unknown auth issuance backend: %s", backend)
		}
	}
	return nil
}

func (s *Service) SetConfiguredAuthValidationBackends(backends map[string]struct{}) error {
	s.configuredAuthValidationBackends = make(map[routemodel.AuthValidationBackend]struct{})
	for backend := range backends {
		switch backend {
		case routemodel.AuthValidationBackendJWKS.String():
			s.configuredAuthValidationBackends[routemodel.AuthValidationBackendJWKS] = struct{}{}
		case routemodel.AuthValidationBackendDatabase.String():
			s.configuredAuthValidationBackends[routemodel.AuthValidationBackendDatabase] = struct{}{}
		default:
			s.logger.Warn("Unknown auth validation backend configured", zap.String("backend", backend))
			return fmt.Errorf("unknown auth validation backend: %s", backend)
		}
	}
	return nil
}

func New(params ServiceParams, logger *zap.Logger) (*Service, error) {
	if params.Uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if params.Transactor == nil {
		return nil, fmt.Errorf("transactor is required")
	}
	if logger == nil {
		return nil, fmt.Errorf("logger is required")
	}
	return &Service{
		uow:        params.Uow,
		transactor: params.Transactor,
		logger:     logger.Named("route-auth-service"),
	}, nil
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*routemodel.AuthConfig, error) {
	config, err := s.uow.AuthConfig().GetRouteAuthConfig(ctx, cmd.RouteID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Auth config not found for this route.")
		}
		s.logger.Error("Failed to get auth config", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to get auth config: %w", err)
	}
	return config, nil
}

func (s *Service) Create(ctx context.Context, cmd CreateCommand) (*routemodel.AuthConfig, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	var created *routemodel.AuthConfig
	err := s.transactor.WithinTransaction(ctx, func(uow uow.UnitOfWork) error {
		route, err := uow.Routes().Get(ctx, routerepo.WithIDs(cmd.RouteID))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return inerrors.NewNotFoundError("Route not found.")
			}
			s.logger.Error("Failed to get route", zap.Error(err))
			return fmt.Errorf("failed to get route: %w", err)
		}

		config := &routemodel.AuthConfig{
			RouteID:        route.ID,
			Enabled:        false,
			IssueTokens:    cmd.IssueTokens,
			ValidateTokens: cmd.ValidateTokens,
		}

		if err := uow.AuthConfig().CreateAuthConfig(ctx, config); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return inerrors.NewAlreadyExistsError("Auth config already exists for this route.")
			}
			s.logger.Error("Failed to create auth config", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to create auth config: %w", err)
		}

		if err := s.createIssuance(ctx, uow, cmd); err != nil {
			return err
		}

		if err := s.createValidation(ctx, uow, cmd); err != nil {
			return err
		}

		created, err = s.refetchAuthConfig(ctx, uow, route.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// Update replaces the existing auth config for a route with the new configuration provided in the UpdateCommand.
// It does not change the enabled state of the auth config. If you want to enable or disable the auth config, use the Enable or Disable methods instead.
//
// Omitted IssuanceSpec or ValidationSpec will result in deletion of the corresponding configuration in the database.
// If you want to keep the existing configuration, you must provide it in the UpdateCommand.
func (s *Service) Update(ctx context.Context, cmd UpdateCommand) (*routemodel.AuthConfig, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	var updated *routemodel.AuthConfig
	err := s.transactor.WithinTransaction(ctx, func(uow uow.UnitOfWork) error {
		config, err := uow.AuthConfig().GetRouteAuthConfig(ctx, cmd.RouteID)
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return inerrors.NewNotFoundError("Auth config not found for this route.")
			}
			s.logger.Error("Failed to get auth config", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
			return fmt.Errorf("failed to get auth config: %w", err)
		}

		if cmd.Issuance != nil {
			if _, configured := s.configuredAuthIssuanceBackends[cmd.Issuance.Backend]; !configured {
				return inerrors.NewConflictError(fmt.Sprintf("Auth issuance backend %s is not configured.", cmd.Issuance.Backend))
			}
		}

		if cmd.Validation != nil {
			if _, configured := s.configuredAuthValidationBackends[cmd.Validation.Backend]; !configured {
				return inerrors.NewConflictError(fmt.Sprintf("Auth validation backend %s is not configured.", cmd.Validation.Backend))
			}
		}

		spec := cmd.toRepoSpec(config.Enabled)
		if err := uow.AuthConfig().ReplaceAuthConfig(ctx, spec, cmd.RouteID, config.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return inerrors.NewConflictError("Auth config was modified by another process. Please retry.")
			}
			s.logger.Error("Failed to update auth config", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
			return fmt.Errorf("failed to update auth config: %w", err)
		}

		updated, err = s.refetchAuthConfig(ctx, uow, cmd.RouteID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) Enable(ctx context.Context, cmd EnableCommand) (*routemodel.AuthConfig, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	var enabled *routemodel.AuthConfig
	rebuild := false
	err := s.transactor.WithinTransaction(ctx, func(uow uow.UnitOfWork) error {
		config, err := s.getAuthConfig(ctx, uow, cmd.RouteID)
		if err != nil {
			return err
		}

		if config.Enabled {
			return inerrors.NewConflictError("Auth config is already enabled for this route.")
		}

		route, err := s.getRoute(ctx, uow, cmd.RouteID)
		if err != nil {
			return err
		}
		if route.Enabled {
			rebuild = true
		}

		if config.IssueTokens && config.Issuance == nil {
			return inerrors.NewConflictError("Cannot enable auth config: issuance is required but not configured.")
		}
		if config.ValidateTokens && config.Validation == nil {
			return inerrors.NewConflictError("Cannot enable auth config: validation is required but not configured.")
		}

		if err := config.Validation.Validate(); err != nil {
			return inerrors.NewValidationError("Validation config is invalid.", err)
		}
		if err := config.Issuance.Validate(); err != nil {
			return inerrors.NewValidationError("Issuance config is invalid.", err)
		}

		if err := uow.AuthConfig().SetEnabled(ctx, cmd.RouteID, true, config.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return inerrors.NewConflictError("Auth config was modified by another process. Please retry.")
			}
			s.logger.Error("Failed to enable auth config", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
			return fmt.Errorf("failed to enable auth config: %w", err)
		}

		enabled, err = s.refetchAuthConfig(ctx, uow, cmd.RouteID)
		return err
	})
	if err != nil {
		return nil, err
	}

	if rebuild {
		if err := s.rebuilder.RebuildRoute(ctx, cmd.RouteID); err != nil {
			s.logger.Error("Failed to rebuild route after enabling auth config", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
			return nil, inerrors.NewUnavailableError("Failed to rebuild route after enabling auth config. Please try to disable and enable route manually.")
		}
	}

	return enabled, nil
}

func (s *Service) Disable(ctx context.Context, cmd DisableCommand) (*routemodel.AuthConfig, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	var disabled *routemodel.AuthConfig
	rebuild := false
	err := s.transactor.WithinTransaction(ctx, func(uow uow.UnitOfWork) error {
		config, err := s.getAuthConfig(ctx, uow, cmd.RouteID)
		if err != nil {
			return err
		}

		if !config.Enabled {
			return inerrors.NewConflictError("Auth config is already disabled for this route.")
		}

		route, err := s.getRoute(ctx, uow, cmd.RouteID)
		if err != nil {
			return err
		}
		if route.Enabled {
			rebuild = true
		}

		if err := uow.AuthConfig().SetEnabled(ctx, cmd.RouteID, false, config.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return inerrors.NewConflictError("Auth config was modified by another process. Please retry.")
			}
			s.logger.Error("Failed to disable auth config", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
			return fmt.Errorf("failed to disable auth config: %w", err)
		}
		disabled, err = s.refetchAuthConfig(ctx, uow, cmd.RouteID)
		return err
	})
	if err != nil {
		return nil, err
	}

	if rebuild {
		if err := s.rebuilder.RebuildRoute(ctx, cmd.RouteID); err != nil {
			s.logger.Error("Failed to rebuild route after disabling auth config", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
			return nil, inerrors.NewUnavailableError("Failed to rebuild route after disabling auth config. Please try to disable and enable route manually.")
		}
	}

	return disabled, nil
}

func (s *Service) Delete(ctx context.Context, cmd DeleteCommand) error {
	if err := cmd.Validate(); err != nil {
		return inerrors.NewValidationError("", err)
	}

	return s.transactor.WithinTransaction(ctx, func(uow uow.UnitOfWork) error {
		config, err := s.getAuthConfig(ctx, uow, cmd.RouteID)
		if err != nil {
			return err
		}

		if config.Enabled {
			return inerrors.NewConflictError("Cannot delete auth config while it is enabled. Please disable it first.")
		}

		if err := uow.AuthConfig().DeleteAuthConfig(ctx, cmd.RouteID, config.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return inerrors.NewConflictError("Auth config was modified by another process. Please retry.")
			}
			s.logger.Error("Failed to delete auth config", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
			return fmt.Errorf("failed to delete auth config: %w", err)
		}
		return nil
	})
}

func (s *Service) getRoute(ctx context.Context, uow uow.UnitOfWork, routeID uuid.UUID) (*routemodel.Route, error) {
	route, err := uow.Routes().Get(ctx, routerepo.WithIDs(routeID))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Route not found.")
		}
		s.logger.Error("Failed to get route", zap.String("route_id", routeID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to get route: %w", err)
	}
	return route, nil
}

func (s *Service) getAuthConfig(ctx context.Context, uow uow.UnitOfWork, routeID uuid.UUID) (*routemodel.AuthConfig, error) {
	config, err := uow.AuthConfig().GetRouteAuthConfig(ctx, routeID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Auth config not found for this route.")
		}
		s.logger.Error("Failed to get auth config", zap.String("route_id", routeID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to get auth config: %w", err)
	}
	return config, nil
}

func (s *Service) refetchAuthConfig(ctx context.Context, uow uow.UnitOfWork, routeID uuid.UUID) (*routemodel.AuthConfig, error) {
	config, err := uow.AuthConfig().GetRouteAuthConfig(ctx, routeID)
	if err != nil {
		s.logger.Error("Failed to refetch auth config", zap.String("route_id", routeID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to refetch auth config: %w", err)
	}
	return config, nil
}

func (s *Service) createIssuance(ctx context.Context, uow uow.UnitOfWork, cmd CreateCommand) error {
	if cmd.Issuance == nil {
		return nil
	}

	if _, configured := s.configuredAuthIssuanceBackends[cmd.Issuance.Backend]; !configured {
		return inerrors.NewConflictError(fmt.Sprintf("Auth issuance backend %s is not configured.", cmd.Issuance.Backend))
	}

	issuance := buildIssuance(cmd)
	if err := uow.AuthConfig().CreateAuthIssuance(ctx, issuance); err != nil {
		if errors.Is(err, database.ErrDuplicatedKey) {
			return inerrors.NewAlreadyExistsError("Auth issuance already exists for this route.")
		}
		s.logger.Error("Failed to create auth issuance", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
		return fmt.Errorf("failed to create auth issuance: %w", err)
	}
	return nil
}

func (s *Service) createValidation(ctx context.Context, uow uow.UnitOfWork, cmd CreateCommand) error {
	if cmd.Validation == nil {
		return nil
	}

	if _, configured := s.configuredAuthValidationBackends[cmd.Validation.Backend]; !configured {
		return inerrors.NewConflictError(fmt.Sprintf("Auth validation backend %s is not configured.", cmd.Validation.Backend))
	}

	validation := buildValidation(cmd)
	if err := uow.AuthConfig().CreateAuthValidation(ctx, validation); err != nil {
		if errors.Is(err, database.ErrDuplicatedKey) {
			return inerrors.NewAlreadyExistsError("Auth validation already exists for this route.")
		}
		s.logger.Error("Failed to create auth validation", zap.String("route_id", cmd.RouteID.String()), zap.Error(err))
		return fmt.Errorf("failed to create auth validation: %w", err)
	}
	return nil
}

func buildIssuance(cmd CreateCommand) *routemodel.AuthIssuance {
	if cmd.Issuance == nil {
		return nil
	}

	return &routemodel.AuthIssuance{
		RouteID:        cmd.RouteID,
		Backend:        cmd.Issuance.Backend,
		KeyID:          cmd.Issuance.KeyID,
		ProviderKeyRef: cmd.Issuance.ProviderKeyRef,
		Algorithm:      cmd.Issuance.Algorithm,
		Issuer:         cmd.Issuance.Issuer,
		Audiences:      cmd.Issuance.Audiences,
		ClaimsMapping:  cmd.Issuance.ClaimsMapping,
		TTL:            cmd.Issuance.TTL,
	}
}

func buildValidation(cmd CreateCommand) *routemodel.AuthValidation {
	if cmd.Validation == nil {
		return nil
	}

	return &routemodel.AuthValidation{
		RouteID:                          cmd.RouteID,
		Backend:                          cmd.Validation.Backend,
		JWKSUrl:                          cmd.Validation.JWKSUrl,
		ExpectedIssuer:                   cmd.Validation.ExpectedIssuer,
		ExpectedAudiences:                cmd.Validation.ExpectedAudiences,
		ExpectedAudienceMatchingStrategy: cmd.Validation.ExpectedAudienceMatchingStrategy,
		AllowedAlgorithms:                cmd.Validation.AllowedAlgorithms,
		RequiredClaims:                   cmd.Validation.RequiredClaims,
	}
}
