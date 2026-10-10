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

package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"time"

	"github.com/mikhail5545/wasmforge/internal/database/uow"
	inerrors "github.com/mikhail5545/wasmforge/internal/errors"
	configmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/config"
	entrymodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/entry"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/proxy/server"
	"github.com/mikhail5545/wasmforge/internal/storage/materials"
	"go.uber.org/zap"
)

type Service struct {
	server           *server.Server
	materialProvider materials.Provider
	uow              uow.UnitOfWork
	logger           *zap.Logger
}

func (s *Service) SetServer(srv *server.Server) {
	s.server = srv
}

func New(materialProvider materials.Provider, uow uow.UnitOfWork, logger *zap.Logger) (*Service, error) {
	if materialProvider == nil {
		return nil, fmt.Errorf("material provider is required")
	}
	if uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if logger == nil {
		return nil, fmt.Errorf("logger is required")
	}
	return &Service{
		materialProvider: materialProvider,
		uow:              uow,
		logger:           logger.With(zap.String("component", "proxy_server_service")),
	}, nil
}

func (s *Service) StartServer(ctx context.Context) error {
	s.logger.Info("starting proxy server")
	config, err := s.uow.Config().Get(ctx)
	if err != nil {
		s.logger.Error("failed to get proxy config for server start", zap.Error(err))
		return fmt.Errorf("failed to get proxy config for server start: %w", err)
	}

	var tlsCfg *tls.Config
	if config.TLSEnabled {
		tlsCfg, err = s.loadTLSConfig(ctx, config)
		if err != nil {
			s.logger.Error("failed to load TLS material for server start", zap.Error(err))
			return fmt.Errorf("failed to load TLS material for server start: %w", err)
		}
	}

	errChan := make(chan error, 1)
	go s.server.Start(config, tlsCfg, errChan)

	select {
	case err := <-errChan:
		if err != nil {
			s.logger.Error("failed to start proxy server", zap.Error(err))
			return fmt.Errorf("failed to start proxy server: %w", err)
		}
	case <-time.After(5 * time.Second):
		return inerrors.NewCanceledError("Proxy server startup timed out.")
	}
	return nil
}

func (s *Service) loadTLSConfig(ctx context.Context, config *configmodel.Config) (*tls.Config, error) {
	if config == nil {
		return nil, fmt.Errorf("proxy config is nil")
	}
	if config.TLSMaterialID == nil {
		return nil, fmt.Errorf("TLS is enabled but no TLS crypto material is associated with proxy config")
	}
	if s.materialProvider == nil {
		return nil, fmt.Errorf("crypto material provider is not configured")
	}

	loaded, err := s.materialProvider.LoadMaterial(ctx, materials.LoadMaterialParams{
		MaterialID: config.TLSMaterialID,
	})
	if err != nil {
		return nil, fmt.Errorf("load TLS crypto material: %w", err)
	}
	if loaded.Material.Kind != materialmodel.CryptoMaterialKindKeyPair {
		return nil, fmt.Errorf("TLS crypto material must be a key pair, got %q", loaded.Material.Kind)
	}

	var certPEM, keyPEM []byte
	for _, entry := range loaded.Entries {
		if entry.Reader == nil {
			return nil, fmt.Errorf("TLS crypto material entry %s has no readable content", entry.ID)
		}
		data, err := io.ReadAll(entry.Reader)
		if err != nil {
			return nil, fmt.Errorf("read TLS crypto material entry %s: %w", entry.ID, err)
		}
		switch entry.EntryType {
		case entrymodel.CryptoMaterialEntryTypeCertificate:
			if certPEM != nil {
				return nil, fmt.Errorf("TLS crypto material contains multiple certificates")
			}
			certPEM = data
		case entrymodel.CryptoMaterialEntryTypePrivateKey:
			if keyPEM != nil {
				return nil, fmt.Errorf("TLS crypto material contains multiple private keys")
			}
			keyPEM = data
		case entrymodel.CryptoMaterialEntryTypePublicKey:
			return nil, fmt.Errorf("TLS crypto material must contain a certificate, not a public key")
		default:
			return nil, fmt.Errorf("unsupported TLS crypto material entry type %q", entry.EntryType)
		}
	}
	if len(certPEM) == 0 || len(keyPEM) == 0 {
		return nil, fmt.Errorf("TLS crypto material must contain one certificate and one private key")
	}

	certificate, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse TLS certificate and private key: %w", err)
	}
	return &tls.Config{Certificates: []tls.Certificate{certificate}}, nil
}

func (s *Service) StopServer(ctx context.Context) error {
	s.logger.Info("stopping proxy server")
	timeoutCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if err := s.server.StopTraffic(timeoutCtx); err != nil {
		s.logger.Error("failed to stop proxy server", zap.Error(err))
		return fmt.Errorf("failed to stop proxy server: %w", err)
	}
	return nil
}

func (s *Service) RestartServer(ctx context.Context) error {
	if err := s.StopServer(ctx); err != nil {
		s.logger.Error("failed to stop proxy server", zap.Error(err))
		return fmt.Errorf("failed to stop proxy server for restart: %w", err)
	}

	if err := s.StartServer(ctx); err != nil {
		s.logger.Error("failed to start proxy server after stop", zap.Error(err))
		return fmt.Errorf("failed to start proxy server after stop: %w", err)
	}
	return nil
}

func (s *Service) IsRunning() bool {
	return s.server.HTTPServerInstance() != nil
}
