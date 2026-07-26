package deployment

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"gorm.io/gorm"
)

func (s *Service) Create(ctx context.Context, model *deploymentmodel.Deployment) error {
	if model.Enabled {
		return fmt.Errorf("deployments must be created disabled and enabled explicitly")
	}
	appType, err := s.repository.GetAppType(ctx, model.AppID)
	if err != nil {
		return err
	}
	if err := model.ValidateFor(appType); err != nil {
		return err
	}
	return s.repository.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repository := s.repository.WithTx(tx)
		if err := repository.Create(ctx, model); err != nil {
			return fmt.Errorf("create deployment: %w", err)
		}
		return appendRevision(ctx, repository, model, deploymentmodel.RevisionActionCreated, nil)
	})
}

func (s *Service) ListByRoute(ctx context.Context, routeID uuid.UUID) ([]deploymentmodel.Deployment, error) {
	return s.repository.ListByRoute(ctx, routeID)
}

func (s *Service) ListRevisions(ctx context.Context, deploymentID uuid.UUID) ([]deploymentmodel.DeploymentRevision, error) {
	if deploymentID == uuid.Nil {
		return nil, fmt.Errorf("deployment ID is required")
	}
	return s.repository.ListRevisions(ctx, deploymentID)
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, desired *deploymentmodel.Deployment) (*deploymentmodel.DeploymentRevision, error) {
	if desired == nil {
		return nil, fmt.Errorf("deployment is required")
	}
	current, err := s.repository.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if current.Enabled || desired.Enabled {
		return nil, fmt.Errorf("deployment must be disabled before updating")
	}
	desired.ID, desired.CreatedAt, desired.UpdatedAt = current.ID, current.CreatedAt, current.UpdatedAt
	desired.Revision = current.Revision
	appType, err := s.repository.GetAppType(ctx, desired.AppID)
	if err != nil {
		return nil, err
	}
	if err := desired.ValidateFor(appType); err != nil {
		return nil, err
	}
	var revision deploymentmodel.DeploymentRevision
	if err := s.repository.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repository := s.repository.WithTx(tx)
		if err := repository.Update(ctx, desired); err != nil {
			return err
		}
		snapshot, err := deploymentmodel.EncodeSnapshot(desired)
		if err != nil {
			return err
		}
		revision = deploymentmodel.DeploymentRevision{
			DeploymentID: id, Action: deploymentmodel.RevisionActionUpdated, Snapshot: snapshot,
		}
		if err := repository.AppendRevision(ctx, &revision); err != nil {
			return err
		}
		desired.Revision = revision.Number
		return nil
	}); err != nil {
		return nil, err
	}
	return &revision, nil
}

func (s *Service) SetEnabled(ctx context.Context, id uuid.UUID, enabled bool) error {
	model, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if model.Enabled == enabled {
		return fmt.Errorf("deployment enabled state is already %t", enabled)
	}
	if enabled {
		appType, err := s.repository.GetAppType(ctx, model.AppID)
		if err != nil {
			return err
		}
		if err := model.ValidateFor(appType); err != nil {
			return err
		}
	}
	previous := *model
	action := deploymentmodel.RevisionActionDisabled
	if enabled {
		action = deploymentmodel.RevisionActionEnabled
	}
	if err := s.repository.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repository := s.repository.WithTx(tx)
		if err := repository.SetEnabled(ctx, id, enabled); err != nil {
			return err
		}
		model.Enabled = enabled
		return appendRevision(ctx, repository, model, action, nil)
	}); err != nil {
		return err
	}
	return s.rebuildOrCompensate(ctx, model, &previous)
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	model, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if model.Enabled {
		return fmt.Errorf("enabled deployments must be disabled before deletion")
	}
	return s.repository.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repository := s.repository.WithTx(tx)
		if err := appendRevision(ctx, repository, model, deploymentmodel.RevisionActionDeleted, nil); err != nil {
			return err
		}
		return repository.Delete(ctx, id)
	})
}

func (s *Service) Rollback(ctx context.Context, id uuid.UUID, number uint64) (*deploymentmodel.DeploymentRevision, error) {
	if number == 0 {
		return nil, fmt.Errorf("revision number must be greater than zero")
	}
	current, err := s.repository.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	target, err := s.repository.GetRevision(ctx, id, number)
	if err != nil {
		return nil, err
	}
	snapshot, err := target.DecodeSnapshot()
	if err != nil {
		return nil, err
	}
	previous := *current
	snapshot.Apply(current)
	appType, err := s.repository.GetAppType(ctx, current.AppID)
	if err != nil {
		return nil, err
	}
	if err := current.ValidateFor(appType); err != nil {
		return nil, fmt.Errorf("validate rollback target: %w", err)
	}
	var revision deploymentmodel.DeploymentRevision
	if err := s.repository.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repository := s.repository.WithTx(tx)
		if err := repository.Update(ctx, current); err != nil {
			return err
		}
		revision = deploymentmodel.DeploymentRevision{
			DeploymentID: id, Action: deploymentmodel.RevisionActionRolledBack, SourceNumber: &number,
		}
		snapshotJSON, err := deploymentmodel.EncodeSnapshot(current)
		if err != nil {
			return err
		}
		revision.Snapshot = snapshotJSON
		if err := repository.AppendRevision(ctx, &revision); err != nil {
			return err
		}
		current.Revision = revision.Number
		return nil
	}); err != nil {
		return nil, err
	}
	if err := s.rebuildOrCompensate(ctx, current, &previous); err != nil {
		return nil, err
	}
	return &revision, nil
}

func appendRevision(ctx context.Context, repository deploymentrepo.Repository, model *deploymentmodel.Deployment, action deploymentmodel.RevisionAction, source *uint64) error {
	snapshot, err := deploymentmodel.EncodeSnapshot(model)
	if err != nil {
		return err
	}
	revision := deploymentmodel.DeploymentRevision{
		DeploymentID: model.ID, Action: action, Snapshot: snapshot, SourceNumber: source,
	}
	if err := repository.AppendRevision(ctx, &revision); err != nil {
		return err
	}
	model.Revision = revision.Number
	return nil
}

func (s *Service) rebuildOrCompensate(ctx context.Context, applied, previous *deploymentmodel.Deployment) error {
	if s.rebuilder == nil {
		return nil
	}
	if err := s.rebuilder.RebuildRoute(ctx, applied.RouteID); err != nil {
		compensationErr := s.repository.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			repository := s.repository.WithTx(tx)
			if updateErr := repository.Update(ctx, previous); updateErr != nil {
				return updateErr
			}
			return appendRevision(ctx, repository, previous, deploymentmodel.RevisionActionRebuildCompensated, nil)
		})
		return errors.Join(fmt.Errorf("rebuild route: %w", err), compensationErr)
	}
	return nil
}
