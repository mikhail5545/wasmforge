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

package token

import (
	"testing"
)

func TestValidateAnyAudience(t *testing.T) {
	for _, tt := range []struct {
		name     string
		parsed   []string
		expected []string
		wantErr  bool
	}{
		{
			name:     "any audience matches",
			parsed:   []string{"aud1", "aud2", "aud3"},
			expected: []string{"aud2", "aud4"},
			wantErr:  false,
		},
		{
			name:     "no audience matches",
			parsed:   []string{"aud1", "aud2", "aud3"},
			expected: []string{"aud4", "aud5"},
			wantErr:  true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := validateAnyAudience(tt.parsed, tt.expected)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateAnyAudience() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateExactAudience(t *testing.T) {
	for _, tt := range []struct {
		name     string
		parsed   []string
		expected []string
		wantErr  bool
	}{
		{
			name:     "exact audience matches",
			parsed:   []string{"aud1", "aud2"},
			expected: []string{"aud1", "aud2"},
			wantErr:  false,
		},
		{
			name:     "exact audience does not match",
			parsed:   []string{"aud1", "aud2"},
			expected: []string{"aud1", "aud3"},
			wantErr:  true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := validateExactAudience(tt.parsed, tt.expected)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateExactAudience() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateSubsetAudience(t *testing.T) {
	for _, tt := range []struct {
		name     string
		parsed   []string
		expected []string
		wantErr  bool
	}{
		{
			name:     "subset audience matches",
			parsed:   []string{"aud1"},
			expected: []string{"aud1", "aud2"},
			wantErr:  false,
		},
		{
			name:     "subset audience matches with multiple",
			parsed:   []string{"aud1", "aud2"},
			expected: []string{"aud1", "aud2", "aud3"},
			wantErr:  false,
		},
		{
			name:     "subset audience does not match",
			parsed:   []string{"aud3"},
			expected: []string{"aud1", "aud2"},
			wantErr:  true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSubsetAudience(tt.parsed, tt.expected)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateSubsetAudience() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateSupersetAudience(t *testing.T) {
	for _, tt := range []struct {
		name     string
		parsed   []string
		expected []string
		wantErr  bool
	}{
		{
			name:     "superset audience matches",
			parsed:   []string{"aud1", "aud2", "aud3"},
			expected: []string{"aud1", "aud2"},
			wantErr:  false,
		},
		{
			name:     "superset audience does not match",
			parsed:   []string{"aud1"},
			expected: []string{"aud1", "aud2"},
			wantErr:  true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSupersetAudience(tt.parsed, tt.expected)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateSupersetAudience() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
