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

package pagination

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PageTokenPayload struct {
	CursorValue any    `json:"v"`
	LastID      string `json:"id"`
}

// EncodePageToken encodes the pagination token with the last seen cursor value and ID.
func EncodePageToken(val any, id uuid.UUID) string {
	// Ensure time is in UTC
	if t, ok := val.(time.Time); ok {
		val = t.UTC()
	}
	p := PageTokenPayload{
		CursorValue: val,
		LastID:      id.String(),
	}
	b, _ := json.Marshal(p)
	return base64.RawURLEncoding.EncodeToString(b)
}

func DecodePageToken(token string) (any, uuid.UUID, error) {
	if token == "" {
		return nil, uuid.Nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, uuid.Nil, err
	}
	var p PageTokenPayload
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, uuid.Nil, err
	}
	id, err := uuid.Parse(p.LastID)
	if err != nil {
		return nil, uuid.Nil, err
	}
	return p.CursorValue, id, nil
}

func normalizeOrderDirection(dir string) string {
	if dir == "ASC" || dir == "asc" {
		return "ASC"
	}
	return "DESC"
}

type ApplyCursorParams struct {
	PageSize       int
	PageToken      string
	TableName      string
	OrderField     string
	OrderDirection string
}

var safeColumnName = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

// ApplyCursor applies cursor-based pagination to the given GORM DB query based on the provided parameters.
// TableName is required and should specify the name of the base table on which pagination is being applied
// to prevent ambiguous column reference errors when joins are used.
func ApplyCursor(db *gorm.DB, params ApplyCursorParams) (*gorm.DB, error) {
	if params.PageSize < 0 {
		return nil, errors.New("page_size must be non-negative")
	}
	if !safeColumnName.MatchString(params.OrderField) {
		return nil, fmt.Errorf("invalid order field: %s", params.OrderField)
	}
	params.OrderDirection = normalizeOrderDirection(params.OrderDirection)

	cursorVal, lastID, err := DecodePageToken(params.PageToken)
	if err != nil {
		return nil, fmt.Errorf("invalid page token: %w", err)
	}

	tableAndField := fmt.Sprintf("%s.%s", params.TableName, params.OrderField)
	orderExpr := fmt.Sprintf("%s %s, %s.id %s", tableAndField, params.OrderDirection, params.TableName, params.OrderDirection)

	db = db.Order(orderExpr).Limit(params.PageSize + 1) // Fetch one extra to check for next page

	if cursorVal != nil && lastID != uuid.Nil {
		op := ">"
		if params.OrderDirection == "DESC" {
			op = "<"
		}
		db = db.Where(fmt.Sprintf("(%s, %s.id) %s (?, ?)", tableAndField, params.TableName, op), cursorVal, lastID)
	}
	return db, nil
}
