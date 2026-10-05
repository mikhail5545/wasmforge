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

package fs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"go.uber.org/zap"
)

type Config struct {
	DataRoot              string
	MaxSizeBytes          int64
	TempBucket            string
	ArtifactsBucket       string
	CryptoMaterialsBucket string
}

type ObjectStore struct {
	cfg    Config
	logger *zap.Logger
}

func New(cfg Config, logger *zap.Logger) *ObjectStore {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &ObjectStore{cfg: cfg, logger: logger.Named("filesystem-object-store")}
}

func (s *ObjectStore) Put(_ context.Context, data core.PutObjectData) (core.ObjectInfo, error) {
	physicalBucket, err := s.resolveBucket(data.Ref)
	if err != nil {
		return core.ObjectInfo{}, fmt.Errorf("failed to resolve bucket: %w", err)
	}

	path := filepath.Join(s.cfg.DataRoot, physicalBucket, data.Ref.Key)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return core.ObjectInfo{}, fmt.Errorf("failed to create object directory: %w", err)
	}
	dest, err := os.Create(data.Ref.Key)
	if err != nil {
		return core.ObjectInfo{}, err
	}
	defer func() {
		if err := dest.Close(); err != nil {
			s.logger.Error("failed to close file", zap.Error(err))
		}
	}()

	hasher := sha256.New()
	s.logger.Debug("starting to stream object into storage", zap.String("key", data.Ref.Key))
	written, err := io.Copy(io.MultiWriter(dest, hasher), io.LimitReader(data.R, s.cfg.MaxSizeBytes))
	if err != nil {
		s.logger.Error("failed to write object", zap.Error(err))
		return core.ObjectInfo{}, fmt.Errorf("failed to write object: %w", err)
	}
	if written > s.cfg.MaxSizeBytes {
		s.logger.Warn("data exceeded size limit while streaming", zap.Int64("max_size_bytes", s.cfg.MaxSizeBytes), zap.Int64("written_bytes", written))
		if removeErr := os.Remove(data.Ref.Key); removeErr != nil {
			s.logger.Error("failed to remove oversized destination file", zap.Error(removeErr))
		}
		return core.ObjectInfo{}, core.NewSizeLimitExceededError("written file exceeds maximum allowed size")
	}

	hash := hex.EncodeToString(hasher.Sum(nil))
	if data.ChecksumSHA256Hex != "" {
		expected, err := hex.DecodeString(data.ChecksumSHA256Hex)
		if err != nil || len(expected) != sha256.Size || hex.EncodeToString(expected) != hash {
			if removeErr := os.Remove(data.Ref.Key); removeErr != nil {
				s.logger.Error("failed to remove object after checksum mismatch", zap.Error(removeErr))
			}
			return core.ObjectInfo{}, fmt.Errorf("checksum mismatch after upload for object %s: expected %s, got %s", data.Ref.Key, data.ChecksumSHA256Hex, hash)
		}
	}
	s.logger.Debug("object saved successfully", zap.Int64("bytes_written", written), zap.String("key", data.Ref.Key))
	return core.ObjectInfo{
		Ref:       data.Ref,
		SizeBytes: written,
		Checksum:  hash,
	}, nil
}

func (s *ObjectStore) Get(_ context.Context, ref core.ObjectRef) (io.ReadCloser, core.ObjectInfo, error) {
	physicalBucket, err := s.resolveBucket(ref)
	if err != nil {
		return nil, core.ObjectInfo{}, fmt.Errorf("failed to resolve bucket: %w", err)
	}
	path := filepath.Join(s.cfg.DataRoot, physicalBucket, ref.Key)
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, core.ObjectInfo{}, core.NewObjectNotFoundError(ref.Key)
		}
		s.logger.Error("failed to open file", zap.Error(err))
		return nil, core.ObjectInfo{}, fmt.Errorf("failed to open file: %w", err)
	}
	stat, err := file.Stat()
	if err != nil {
		_ = file.Close()
		s.logger.Error("failed to stat file", zap.Error(err))
		return nil, core.ObjectInfo{}, fmt.Errorf("failed to stat file: %w", err)
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		_ = file.Close()
		return nil, core.ObjectInfo{}, fmt.Errorf("failed to calculate object checksum: %w", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		_ = file.Close()
		return nil, core.ObjectInfo{}, fmt.Errorf("failed to rewind object after calculating checksum: %w", err)
	}
	return file, core.ObjectInfo{
		Ref:       ref,
		SizeBytes: stat.Size(),
		Checksum:  hex.EncodeToString(hasher.Sum(nil)),
	}, nil
}

func (s *ObjectStore) Delete(_ context.Context, ref core.ObjectRef) error {
	physicalBucket, err := s.resolveBucket(ref)
	if err != nil {
		return fmt.Errorf("failed to resolve bucket: %w", err)
	}
	path := filepath.Join(s.cfg.DataRoot, physicalBucket, ref.Key)
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.logger.Warn("file does not exist, nothing to delete", zap.String("key", ref.Key))
			return core.NewObjectNotFoundError(ref.Key)
		}
		s.logger.Error("failed to remove file", zap.Error(err))
		return fmt.Errorf("failed to remove file: %w", err)
	}
	return nil
}

func (s *ObjectStore) Exists(_ context.Context, ref core.ObjectRef) (bool, error) {
	physicalBucket, err := s.resolveBucket(ref)
	if err != nil {
		return false, fmt.Errorf("failed to resolve bucket: %w", err)
	}
	path := filepath.Join(s.cfg.DataRoot, physicalBucket, ref.Key)
	_, err = os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		s.logger.Error("failed to stat file", zap.Error(err))
		return false, fmt.Errorf("failed to stat file: %w", err)
	}
	return true, nil
}

func (s *ObjectStore) Kind() core.Provider {
	return core.ProviderLocalFS
}

func (s *ObjectStore) resolveBucket(ref core.ObjectRef) (string, error) {
	if ref.Bucket == "" {
		return "", fmt.Errorf("bucket cannot be empty")
	}
	if ref.Key == "" {
		return "", fmt.Errorf("key cannot be empty")
	}
	switch ref.Bucket {
	case core.BucketTemp:
		return s.cfg.TempBucket, nil
	case core.BucketArtifacts:
		return s.cfg.ArtifactsBucket, nil
	case core.BucketCryptoMaterials:
		return s.cfg.CryptoMaterialsBucket, nil
	default:
		return "", fmt.Errorf("unsupported bucket type: %s", ref.Bucket)
	}
}
