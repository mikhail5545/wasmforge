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
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"go.uber.org/zap"
)

type Config struct {
	AccessKey    string
	SecretKey    string
	Region       string
	Endpoint     string
	MaxSizeBytes int64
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

	clientCfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(cfg.Region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")),
	)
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
	res, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket:       aws.String(ref.Bucket.String()),
		Key:          aws.String(ref.Key),
		ChecksumMode: types.ChecksumModeEnabled,
	})
	if err != nil {
		s.logger.Error("failed to get object from S3", zap.Error(err), zap.String("bucket", ref.Bucket.String()), zap.String("key", ref.Key))
		return nil, core.ObjectInfo{}, fmt.Errorf("failed to get object from S3: %w", err)
	}

	checksum := ""
	if res.ChecksumSHA256 != nil {
		if decoded, err := base64.StdEncoding.DecodeString(*res.ChecksumSHA256); err == nil {
			checksum = hex.EncodeToString(decoded)
		}
	}

	return res.Body, core.ObjectInfo{
		Ref:       ref,
		SizeBytes: aws.ToInt64(res.ContentLength),
		Checksum:  checksum,
	}, nil
}

func (s *ObjectStore) Exists(ctx context.Context, ref core.ObjectRef) (bool, error) {
	_, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(ref.Bucket.String()),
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

func (s *ObjectStore) Put(ctx context.Context, ref core.ObjectRef, r io.Reader) (core.ObjectInfo, error) {
	// Stage the request body on disk so the checksum can be sent with the S3
	// request without retaining up to MaxSizeBytes in memory.
	body, err := os.CreateTemp("", "wasmforge-s3-upload-*")
	if err != nil {
		return core.ObjectInfo{}, fmt.Errorf("failed to create temporary upload file: %w", err)
	}
	bodyPath := body.Name()
	defer func() {
		if err := body.Close(); err != nil {
			s.logger.Error("failed to close temporary upload file", zap.Error(err))
		}
		if err := os.Remove(bodyPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.logger.Error("failed to remove temporary upload file", zap.Error(err))
		}
	}()

	hasher := sha256.New()
	copyLimit := s.cfg.MaxSizeBytes
	if copyLimit < 1<<63-1 {
		copyLimit++
	}
	n, err := io.Copy(io.MultiWriter(body, hasher), io.LimitReader(r, copyLimit))
	if err != nil {
		s.logger.Error("failed to read object data", zap.Error(err), zap.String("bucket", ref.Bucket.String()), zap.String("key", ref.Key))
		return core.ObjectInfo{}, fmt.Errorf("failed to read object data: %w", err)
	}
	if n > s.cfg.MaxSizeBytes {
		s.logger.Error("object size exceeds maximum allowed size",
			zap.Int64("max_size_bytes", s.cfg.MaxSizeBytes),
			zap.String("bucket", ref.Bucket.String()),
			zap.String("key", ref.Key))
		return core.ObjectInfo{}, core.NewSizeLimitExceededError("object size exceeds maximum allowed size")
	}

	checksumBytes := hasher.Sum(nil)
	checksumString := hex.EncodeToString(checksumBytes)
	checksumS3 := base64.StdEncoding.EncodeToString(checksumBytes)
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return core.ObjectInfo{}, fmt.Errorf("failed to seek temporary upload file: %w", err)
	}

	res, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:         aws.String(ref.Bucket.String()),
		Key:            aws.String(ref.Key),
		ChecksumSHA256: aws.String(checksumS3),
		Body:           body,
	})
	if err != nil {
		s.logger.Error("failed to put object to S3", zap.Error(err), zap.String("bucket", ref.Bucket.String()), zap.String("key", ref.Key))
		return core.ObjectInfo{}, fmt.Errorf("failed to put object to S3: %w", err)
	}

	if res.ChecksumSHA256 == nil {
		s.logger.Error("S3 did not return a checksum", zap.String("bucket", ref.Bucket.String()), zap.String("key", ref.Key))
		return core.ObjectInfo{}, fmt.Errorf("s3 did not return a checksum for object %s/%s", ref.Bucket, ref.Key)
	}

	if *res.ChecksumSHA256 != checksumS3 {
		if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(ref.Bucket.String()),
			Key:    aws.String(ref.Key),
		}); err != nil {
			s.logger.Error("failed to delete object after checksum mismatch",
				zap.Error(err),
				zap.String("bucket", ref.Bucket.String()),
				zap.String("key", ref.Key))
		}
		s.logger.Error("checksum mismatch after upload",
			zap.String("bucket", ref.Bucket.String()),
			zap.String("key", ref.Key),
			zap.String("expected_checksum", checksumS3),
			zap.String("actual_checksum", *res.ChecksumSHA256))
		return core.ObjectInfo{}, fmt.Errorf(
			"checksum mismatch after upload for object %s/%s: expected %s, got %s",
			ref.Bucket, ref.Key, checksumS3, *res.ChecksumSHA256,
		)
	}

	return core.ObjectInfo{
		Ref:       ref,
		SizeBytes: int64(n),
		Checksum:  checksumString,
	}, nil
}

func (s *ObjectStore) Delete(ctx context.Context, ref core.ObjectRef) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(ref.Bucket.String()),
		Key:    aws.String(ref.Key),
	})
	if err != nil {
		s.logger.Error("failed to delete object from S3", zap.Error(err), zap.String("bucket", ref.Bucket.String()), zap.String("key", ref.Key))
		return fmt.Errorf("failed to delete object from S3: %w", err)
	}
	return nil
}
