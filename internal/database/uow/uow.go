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
	"strings"

	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	auditrepo "github.com/mikhail5545/wasmforge/internal/database/auth/audit"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	revisionrepo "github.com/mikhail5545/wasmforge/internal/database/deployment/revision"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	configrepo "github.com/mikhail5545/wasmforge/internal/database/proxy/config"
	statsrepo "github.com/mikhail5545/wasmforge/internal/database/proxy/stats"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	"github.com/mikhail5545/wasmforge/internal/database/route/auth"
	methodrepo "github.com/mikhail5545/wasmforge/internal/database/route/method"
	entryrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/entry"
	materialrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/material"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	"gorm.io/gorm"
)

func New(db *gorm.DB, likeEscaper *strings.Replacer) UnitOfWork {
	return &unitOfWork{
		routes:              routerepo.New(db, likeEscaper),
		routeMethods:        methodrepo.New(db),
		deployments:         deploymentrepo.New(db),
		deploymentRevisions: revisionrepo.New(db),
		authConfigs:         auth.New(db),
		apps:                apprepo.New(db, likeEscaper),
		appVersions:         versionrepo.New(db),
		projects:            projectrepo.New(db, likeEscaper),
		cryptoMaterials:     materialrepo.New(db, likeEscaper),
		cryptoEntries:       entryrepo.New(db),
		objects:             objectrepo.New(db, likeEscaper),
		config:              configrepo.New(db),
		stats:               statsrepo.New(db),
		audit:               auditrepo.New(db),
	}
}

type UnitOfWork interface {
	Routes() routerepo.Repository
	RouteMethods() methodrepo.Repository
	Deployments() deploymentrepo.Repository
	DeploymentRevisions() revisionrepo.Repository
	AuthConfig() auth.Repository
	Apps() apprepo.Repository
	AppVersions() versionrepo.Repository
	Projects() projectrepo.Repository
	CryptoMaterials() materialrepo.Repository
	CryptoEntries() entryrepo.Repository
	Objects() objectrepo.Repository
	Config() configrepo.Repository
	Stats() statsrepo.Repository
	Audit() auditrepo.Repository
}

type unitOfWork struct {
	routes              routerepo.Repository
	routeMethods        methodrepo.Repository
	deployments         deploymentrepo.Repository
	deploymentRevisions revisionrepo.Repository
	authConfigs         auth.Repository
	apps                apprepo.Repository
	appVersions         versionrepo.Repository
	projects            projectrepo.Repository
	cryptoMaterials     materialrepo.Repository
	cryptoEntries       entryrepo.Repository
	objects             objectrepo.Repository
	config              configrepo.Repository
	stats               statsrepo.Repository
	audit               auditrepo.Repository
}

func (u *unitOfWork) Audit() auditrepo.Repository {
	return u.audit
}

func (u *unitOfWork) Routes() routerepo.Repository {
	return u.routes
}

func (u *unitOfWork) RouteMethods() methodrepo.Repository {
	return u.routeMethods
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

func (u *unitOfWork) AppVersions() versionrepo.Repository {
	return u.appVersions
}

func (u *unitOfWork) Projects() projectrepo.Repository {
	return u.projects
}

func (u *unitOfWork) CryptoMaterials() materialrepo.Repository {
	return u.cryptoMaterials
}

func (u *unitOfWork) CryptoEntries() entryrepo.Repository {
	return u.cryptoEntries
}

func (u *unitOfWork) Objects() objectrepo.Repository {
	return u.objects
}

func (u *unitOfWork) Config() configrepo.Repository {
	return u.config
}

func (u *unitOfWork) DeploymentRevisions() revisionrepo.Repository {
	return u.deploymentRevisions
}

func (u *unitOfWork) Stats() statsrepo.Repository {
	return u.stats
}
