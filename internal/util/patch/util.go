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

package patch

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/gosimple/slug"
)

// UpdateIfChanged checks if new and cur are different. If they are, it adds the new value to the updates map under the dbField key.
func UpdateIfChanged[T comparable](updates map[string]any, dbField string, new, cur *T) {
	if new == nil {
		return
	}
	if cur == nil {
		updates[dbField] = *new
		return
	}
	if *cur != *new {
		updates[dbField] = *new
	}
}

// Optional is a generic type that represents an optional value of type T.
// It contains a pointer to the value and a boolean indicating whether the value has been set.
type Optional[T any] struct {
	Value *T
	Set   bool
}

func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true

	if strings.TrimSpace(string(data)) == "null" {
		o.Value = nil
		return nil
	}

	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	o.Value = &value
	return nil
}

// GenerateSlug generates a slug based on the provided slugStr or titles. If slugStr is provided and not empty, it uses that to create the slug.
// Otherwise, it concatenates the non-empty titles with hyphens and generates a slug from that.
// If all titles are empty, it returns an empty string.
func GenerateSlug(slugStr *string, titles ...string) string {
	if slugStr != nil && *slugStr != "" {
		return *slugStr
	}

	var validParts []string
	for _, title := range titles {
		if title != "" {
			validParts = append(validParts, title)
		}
	}
	if len(validParts) == 0 {
		return ""
	}

	return slug.Make(strings.Join(validParts, "-"))
}

func EqualJSON(a, b json.RawMessage) (bool, error) {
	if a == nil && b == nil {
		return true, nil
	}
	if a == nil || b == nil {
		return false, nil
	}
	var before, after map[string]any
	if err := json.Unmarshal(a, &before); err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, &after); err != nil {
		return false, err
	}
	return reflect.DeepEqual(before, after), nil
}
