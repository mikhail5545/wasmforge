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
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	"github.com/mikhail5545/wasmforge/internal/database/route/auth"
	"gorm.io/gorm"
)

func New(db *gorm.DB) UnitOfWork {
	return &unitOfWork{
		routes: routerepo.New(db), deployments: deploymentrepo.New(db),
		authConfigs: auth.New(db), apps: apprepo.New(db), projects: projectrepo.New(db),
	}
}

type UnitOfWork interface {
	Routes() routerepo.Repository
	Deployments() deploymentrepo.Repository
	AuthConfig() auth.Repository
	Apps() apprepo.Repository
	Projects() projectrepo.Repository
}

type unitOfWork struct {
	routes      routerepo.Repository
	deployments deploymentrepo.Repository
	authConfigs auth.Repository
	apps        apprepo.Repository
	projects    projectrepo.Repository
}

func (u *unitOfWork) Routes() routerepo.Repository {
	return u.routes
}

func (u *unitOfWork) Deployments() deploymentrepo.Repository {
	return u.deployments
}

func (u *unitOfWork) AuthConfig() auth.Repository {
	return u.authConfigs
}

func (u *unitOfWork) Apps() apprepo.Repository {
	return u.apps
}

func (u *unitOfWork) Projects() projectrepo.Repository {
	return u.projects
}
