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

package uow

import (
	"context"

	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	configrepo "github.com/mikhail5545/wasmforge/internal/database/proxy/config"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	"github.com/mikhail5545/wasmforge/internal/database/route/auth"
	entryrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/entry"
	materialrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/material"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	"gorm.io/gorm"
)

type Transactor interface {
	WithinTransaction(ctx context.Context, fn func(UnitOfWork) error) error
}

type gormTransactor struct {
	db *gorm.DB
}

func NewTransactor(db *gorm.DB) Transactor {
	return &gormTransactor{
		db: db,
	}
}

func (t *gormTransactor) WithinTransaction(ctx context.Context, fn func(uow UnitOfWork) error) error {
	return t.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&unitOfWork{
			routes:          routerepo.New(tx),
			deployments:     deploymentrepo.New(tx),
			authConfigs:     auth.New(tx),
			apps:            apprepo.New(tx),
			projects:        projectrepo.New(tx),
			cryptoEntries:   entryrepo.New(tx),
			cryptoMaterials: materialrepo.New(tx),
			objects:         objectrepo.New(tx),
			config:          configrepo.New(tx),
		})
	})
}
