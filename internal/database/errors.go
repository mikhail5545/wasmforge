/*
 * Copyright (c) 2026. Mikhail Kulik
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published
 * by the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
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
