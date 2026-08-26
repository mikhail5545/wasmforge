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

package validation

import (
	"testing"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/mikhail5545/wasmforge/internal/util/memory"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
)

func TestValidateOptional_string(t *testing.T) {
	for _, tc := range []struct {
		name        string
		value       any
		rules       []validation.Rule
		expectError bool
	}{
		{
			name:        "not set",
			value:       patch.Optional[string]{Set: false},
			rules:       []validation.Rule{validation.Min(10)},
			expectError: false,
		},
		{
			name:        "set with nil value",
			value:       patch.Optional[string]{Set: true, Value: nil},
			rules:       []validation.Rule{validation.Min(10)},
			expectError: false,
		},
		{
			name:        "set with valid value",
			value:       patch.Optional[string]{Set: true, Value: memory.Ptr("valid")},
			rules:       []validation.Rule{validation.Length(1, 20)},
			expectError: false,
		},
		{
			name:        "set with invalid value",
			value:       patch.Optional[string]{Set: true, Value: memory.Ptr("invalid")},
			rules:       []validation.Rule{validation.Length(1, 2)},
			expectError: true,
		},
		{
			name:        "set with invalid type",
			value:       patch.Optional[int64]{Set: true, Value: memory.Ptr(int64(5))},
			rules:       []validation.Rule{validation.Length(1, 20)},
			expectError: true,
		},
		{
			name:        "set with valid value and multiple rules",
			value:       patch.Optional[string]{Set: true, Value: memory.Ptr("valid")},
			rules:       []validation.Rule{validation.Required, validation.Length(1, 20)},
			expectError: false,
		},
		{
			name:        "set with null but required",
			value:       patch.Optional[string]{Set: true, Value: nil},
			rules:       []validation.Rule{validation.Required},
			expectError: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateOptional[string](tc.rules...)(tc.value); (err != nil) != tc.expectError {
				t.Errorf("expected error： %v, got： %v", tc.expectError, err)
			}
		})
	}
}
