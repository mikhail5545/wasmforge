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

package app

import (
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"go.uber.org/zap"
)

// configureRebuilder initializes the rebuilder and sets it in the services that require it.
func (a *App) configureRebuilder() (proxy.Rebuilder, error) {
	rebuilder, err := proxy.NewRebuilder(a.database.uow, a.proxyServer.PipelineFactory(), a.proxyServer.PipelineAuthenticator())
	if err != nil {
		a.logger.Error("failed to initialize rebuilder", zap.Error(err))
		return nil, err
	}

	a.services.deploymentSvc.SetRebuilder(rebuilder)
	a.services.routeSvc.SetRebuilder(rebuilder)
	a.services.routeMethodSvc.SetRebuilder(rebuilder)
	a.services.routeAuthSvc.SetRebuilder(rebuilder)

	return rebuilder, nil
}
