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

package app

import (
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	appversionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	auditrepo "github.com/mikhail5545/wasmforge/internal/database/auth/audit"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	revisionrepo "github.com/mikhail5545/wasmforge/internal/database/deployment/revision"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	configrepo "github.com/mikhail5545/wasmforge/internal/database/proxy/config"
	statsrepo "github.com/mikhail5545/wasmforge/internal/database/proxy/stats"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	routeauthrepo "github.com/mikhail5545/wasmforge/internal/database/route/auth"
	routemethodrepo "github.com/mikhail5545/wasmforge/internal/database/route/method"
	entryrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/entry"
	materialrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/material"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
)

type Repositories struct {
	AppRepo            apprepo.Repository
	AppVersionRepo     appversionrepo.Repository
	ProjectRepo        projectrepo.Repository
	ObjectRepo         objectrepo.Repository
	RouteRepo          routerepo.Repository
	RouteMethodRepo    routemethodrepo.Repository
	AuthConfigRepo     routeauthrepo.Repository
	AuthAuditRepo      auditrepo.Repository
	ProxyConfigRepo    configrepo.Repository
	ProxyStatsRepo     statsrepo.Repository
	DeploymentRepo     deploymentrepo.Repository
	RevisionRepo       revisionrepo.Repository
	CryptoEntryRepo    entryrepo.Repository
	CryptoMaterialRepo materialrepo.Repository
}

func (a *App) setupRepositories() {
	a.repos = &Repositories{
		AppRepo:            apprepo.New(a.db),
		AppVersionRepo:     appversionrepo.New(a.db),
		ProjectRepo:        projectrepo.New(a.db),
		ObjectRepo:         objectrepo.New(a.db),
		RouteRepo:          routerepo.New(a.db),
		RouteMethodRepo:    routemethodrepo.New(a.db),
		AuthConfigRepo:     routeauthrepo.New(a.db),
		AuthAuditRepo:      auditrepo.New(a.db),
		ProxyConfigRepo:    configrepo.New(a.db),
		ProxyStatsRepo:     statsrepo.New(a.db),
		DeploymentRepo:     deploymentrepo.New(a.db),
		RevisionRepo:       revisionrepo.New(a.db),
		CryptoEntryRepo:    entryrepo.New(a.db),
		CryptoMaterialRepo: materialrepo.New(a.db),
	}
}
