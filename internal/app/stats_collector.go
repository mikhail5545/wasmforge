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
	"fmt"
	"time"

	statsservice "github.com/mikhail5545/wasmforge/internal/services/proxy/stats"
	"go.uber.org/zap"
)

func (a *App) setupStatsCollector(cfg StatsCollectionConfig) (*statsservice.Collector, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	defaults := statsservice.DefaultCollectorConfig()
	if cfg.QueueSize > 0 {
		defaults.QueueSize = cfg.QueueSize
	}
	if cfg.FlushIntervalSeconds > 0 {
		defaults.FlushInterval = time.Second * time.Duration(cfg.FlushIntervalSeconds)
	}
	if cfg.PruneIntervalSeconds > 0 {
		defaults.PruneInterval = time.Second * time.Duration(cfg.PruneIntervalSeconds)
	}
	if cfg.RetentionDays > 0 {
		defaults.Retention = time.Hour * 24 * time.Duration(cfg.RetentionDays)
	}
	if cfg.MaxBufferedKeys > 0 {
		defaults.MaxBufferedKeys = cfg.MaxBufferedKeys
	}

	collector, err := statsservice.NewCollector(a.database.uow, defaults, a.logger)
	if err != nil {
		a.logger.Error("failed to initialize stats collector", zap.Error(err))
		return nil, fmt.Errorf("failed to initialize stats collector: %w", err)
	}

	return collector, nil
}
