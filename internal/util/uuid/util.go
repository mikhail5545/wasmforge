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

package uuid

import "github.com/google/uuid"

// MustParseSlice parses a slice of strings into a slice of UUIDs.
// It panics if any string is not a valid UUID. Use this ONLY when
// the input strings have already been strictly validated.
func MustParseSlice(s []string) uuid.UUIDs {
	uuids := make(uuid.UUIDs, len(s))
	for i, str := range s {
		u, err := uuid.Parse(str)
		if err != nil {
			panic(err)
		}
		uuids[i] = u
	}
	return uuids
}

// ParseValidSlice parses a slice of strings into UUIDs, silently
// dropping any strings that are not valid UUIDs.
func ParseValidSlice(s []string) uuid.UUIDs {
	uuids := make(uuid.UUIDs, 0, len(s))
	for _, str := range s {
		if u, err := uuid.Parse(str); err == nil {
			uuids = append(uuids, u)
		}
	}
	return uuids
}

func ParseSlice(s []string) (uuid.UUIDs, error) {
	uuids := make(uuid.UUIDs, len(s))
	for i, str := range s {
		u, err := uuid.Parse(str)
		if err != nil {
			return nil, err
		}
		uuids[i] = u
	}
	return uuids, nil
}

// OmitEmpty removes any Nil UUIDs from the input slice, returning a new slice
// containing only valid UUIDs. This is useful for sanitizing input where
// Nil UUIDs may be present due to parsing errors or uninitialized values.
func OmitEmpty(in uuid.UUIDs) uuid.UUIDs {
	cleaned := make(uuid.UUIDs, 0, len(in))
	for i := range in {
		if in[i] != uuid.Nil {
			cleaned = append(cleaned, in[i])
		}
	}
	return cleaned
}
