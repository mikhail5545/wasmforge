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

package s3

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"go.uber.org/zap"
)

type Config struct {
	AccessKey             string
	SecretKey             string
	Region                string
	Endpoint              string
	TempBucket            string
	CryptoMaterialsBucket string
	ArtifactsBucket       string
	MaxSizeBytes          int64
}

type ObjectStore struct {
	client *s3.Client
	cfg    Config
	logger *zap.Logger
}

func New(ctx context.Context, cfg Config, logger *zap.Logger) (*ObjectStore, error) {
	if cfg.MaxSizeBytes < 0 {
		return nil, fmt.Errorf("maximum object size must not be negative")
	}
	if logger == nil {
		logger = zap.NewNop()
	}

	var opts []func(*config.LoadOptions) error
	if strings.TrimSpace(cfg.Region) != "" {
		opts = append(opts, config.WithRegion(cfg.Region))
	}
	if strings.TrimSpace(cfg.AccessKey) != "" && strings.TrimSpace(cfg.SecretKey) != "" {
		opts = append(opts, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")))
	}

	clientCfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	client := s3.NewFromConfig(clientCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
	})

	return &ObjectStore{
		client: client,
		cfg:    cfg,
		logger: logger.Named("s3-object-store"),
	}, nil
}

func (s *ObjectStore) Get(ctx context.Context, ref core.ObjectRef) (io.ReadCloser, core.ObjectInfo, error) {
	physicalBucket, err := s.resolveBucket(ref)
	if err != nil {
		return nil, core.ObjectInfo{}, fmt.Errorf("failed to resolve bucket: %w", err)
	}

	res, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket:       aws.String(physicalBucket),
		Key:          aws.String(ref.Key),
		ChecksumMode: types.ChecksumModeEnabled,
	})
	if err != nil {
		s.logger.Error("failed to get object from S3", zap.Error(err), zap.String("bucket", ref.Bucket.String()), zap.String("key", ref.Key))
		return nil, core.ObjectInfo{}, fmt.Errorf("failed to get object from S3: %w", err)
	}

	if res.ChecksumSHA256 == nil {
		_ = res.Body.Close()
		return nil, core.ObjectInfo{}, fmt.Errorf("s3 did not return a SHA-256 checksum for object %s/%s", physicalBucket, ref.Key)
	}
	decodedChecksum, err := base64.StdEncoding.DecodeString(*res.ChecksumSHA256)
	if err != nil || len(decodedChecksum) != sha256.Size {
		_ = res.Body.Close()
		if err != nil {
			return nil, core.ObjectInfo{}, fmt.Errorf("s3 returned an invalid SHA-256 checksum for object %s/%s: %w", physicalBucket, ref.Key, err)
		}
		return nil, core.ObjectInfo{}, fmt.Errorf("s3 returned an invalid SHA-256 checksum length for object %s/%s: got %d bytes, want %d", physicalBucket, ref.Key, len(decodedChecksum), sha256.Size)
	}
	checksum := hex.EncodeToString(decodedChecksum)

	return res.Body, core.ObjectInfo{
		Ref:       ref,
		SizeBytes: aws.ToInt64(res.ContentLength),
		Checksum:  checksum,
	}, nil
}

func (s *ObjectStore) Exists(ctx context.Context, ref core.ObjectRef) (bool, error) {
	physicalBucket, err := s.resolveBucket(ref)
	if err != nil {
		return false, fmt.Errorf("failed to resolve bucket: %w", err)
	}

	_, err = s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(physicalBucket),
		Key:    aws.String(ref.Key),
	})
	if err != nil {
		var notFoundErr *types.NotFound
		if ok := errors.As(err, &notFoundErr); ok {
			return false, nil
		}
		return false, fmt.Errorf("failed to check if object exists in S3: %w", err)
	}
	return true, nil
}

func (s *ObjectStore) Put(ctx context.Context, data core.PutObjectData) (core.ObjectInfo, error) {
	physicalBucket, err := s.resolveBucket(data.Ref)
	if err != nil {
		return core.ObjectInfo{}, fmt.Errorf("failed to resolve bucket: %w", err)
	}

	if data.SizeBytes > s.cfg.MaxSizeBytes {
		s.logger.Error("object size exceeds maximum allowed size",
			zap.Int64("max_size_bytes", s.cfg.MaxSizeBytes),
			zap.String("bucket", data.Ref.Bucket.String()),
			zap.String("key", data.Ref.Key))
		return core.ObjectInfo{}, core.NewSizeLimitExceededError("object size exceeds maximum allowed size")
	}

	checksumBytes, err := hex.DecodeString(data.ChecksumSHA256Hex)
	if err != nil {
		return core.ObjectInfo{}, fmt.Errorf("failed to decode checksum hex string: %w", err)
	}
	if len(checksumBytes) != sha256.Size {
		return core.ObjectInfo{}, fmt.Errorf("invalid SHA-256 checksum length: got %d bytes, want %d", len(checksumBytes), sha256.Size)
	}
	checksumS3 := base64.StdEncoding.EncodeToString(checksumBytes)

	res, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:         aws.String(physicalBucket),
		Key:            aws.String(data.Ref.Key),
		ChecksumSHA256: aws.String(checksumS3),
		Body:           data.R,
	})
	if err != nil {
		s.logger.Error("failed to put object to S3", zap.Error(err), zap.String("bucket", physicalBucket), zap.String("key", data.Ref.Key))
		return core.ObjectInfo{}, fmt.Errorf("failed to put object to S3: %w", err)
	}

	if res.ChecksumSHA256 == nil {
		s.logger.Error("S3 did not return a checksum", zap.String("bucket", physicalBucket), zap.String("key", data.Ref.Key))
		return core.ObjectInfo{}, fmt.Errorf("s3 did not return a checksum for object %s/%s", physicalBucket, data.Ref.Key)
	}

	if *res.ChecksumSHA256 != checksumS3 {
		if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(physicalBucket),
			Key:    aws.String(data.Ref.Key),
		}); err != nil {
			s.logger.Error("failed to delete object after checksum mismatch",
				zap.Error(err),
				zap.String("bucket", physicalBucket),
				zap.String("key", data.Ref.Key))
		}
		s.logger.Error("checksum mismatch after upload",
			zap.String("bucket", physicalBucket),
			zap.String("key", data.Ref.Key),
			zap.String("expected_checksum", checksumS3),
			zap.String("actual_checksum", *res.ChecksumSHA256))
		return core.ObjectInfo{}, fmt.Errorf(
			"checksum mismatch after upload for object %s/%s: expected %s, got %s",
			physicalBucket, data.Ref.Key, checksumS3, *res.ChecksumSHA256,
		)
	}

	return core.ObjectInfo{
		Ref:       data.Ref,
		SizeBytes: data.SizeBytes,
		Checksum:  hex.EncodeToString(checksumBytes),
	}, nil
}

func (s *ObjectStore) Delete(ctx context.Context, ref core.ObjectRef) error {
	physicalBucket, err := s.resolveBucket(ref)
	if err != nil {
		return fmt.Errorf("failed to resolve bucket: %w", err)
	}

	_, err = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(physicalBucket),
		Key:    aws.String(ref.Key),
	})
	if err != nil {
		s.logger.Error("failed to delete object from S3", zap.Error(err), zap.String("bucket", physicalBucket), zap.String("key", ref.Key))
		return fmt.Errorf("failed to delete object from S3: %w", err)
	}
	return nil
}

func (s *ObjectStore) Kind() core.Provider {
	return core.ProviderS3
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
