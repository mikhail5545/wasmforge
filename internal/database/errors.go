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

package database

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

var (
	ErrNotFound                = errors.New("requested resource not found")
	ErrValidationFailed        = errors.New("validation failed")
	ErrDuplicatedKey           = errors.New("duplicated key")
	ErrCheckConstraintViolated = errors.New("check constraint violated")
	ErrInvalidTransaction      = errors.New("invalid transaction")
	ErrOptimisticLockConflict  = errors.New("optimistic lock conflict")
)

func NewNotFoundError(v ...any) error {
	return fmt.Errorf("%w: %v", ErrNotFound, v)
}

func NewValidationFailedError(v ...any) error {
	return fmt.Errorf("%w: %v", ErrValidationFailed, v)
}

func NewDuplicatedKeyError(v ...any) error {
	return fmt.Errorf("%w: %v", ErrDuplicatedKey, v)
}

func NewCheckConstraintViolatedError(v ...any) error {
	return fmt.Errorf("%w: %v", ErrCheckConstraintViolated, v)
}

func NewInvalidTransactionError(v ...any) error {
	return fmt.Errorf("%w: %v", ErrInvalidTransaction, v)
}

func NewOptimisticLockConflictError(v ...any) error {
	return fmt.Errorf("%w: %v", ErrOptimisticLockConflict, v)
}

func MapGormError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return NewNotFoundError(err)
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return NewDuplicatedKeyError(err)
	case errors.Is(err, gorm.ErrCheckConstraintViolated):
		return NewCheckConstraintViolatedError(err)
	case errors.Is(err, gorm.ErrEmptySlice),
		errors.Is(err, gorm.ErrInvalidData),
		errors.Is(err, gorm.ErrInvalidField):
		return NewValidationFailedError(err)
	case errors.Is(err, gorm.ErrInvalidTransaction):
		return NewInvalidTransactionError(err)
	default:
		return err
	}
}
