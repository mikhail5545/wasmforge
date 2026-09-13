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

package sqltypes

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

type StringSlice []string
type StringMap map[string]string
type HTTPHeader map[string][]string

func (s StringSlice) Value() (driver.Value, error) {
	if s == nil {
		return nil, nil
	}

	return json.Marshal([]string(s))
}

func (s *StringSlice) Scan(src any) error {
	if s == nil {
		return fmt.Errorf("StringSlice.Scan called on a nil receiver")
	}

	if src == nil {
		*s = nil
		return nil
	}

	var data []byte
	switch value := src.(type) {
	case []byte:
		data = value
	case string:
		data = []byte(value)
	default:
		return fmt.Errorf("StringSlice.Scan: unsupported source type %T", src)
	}

	var res []string
	if err := json.Unmarshal(data, &res); err != nil {
		return fmt.Errorf("StringSlice.Scan: failed to unmarshal JSON: %w", err)
	}

	*s = res
	return nil
}

func (m StringMap) Value() (driver.Value, error) {
	if m == nil {
		return nil, nil
	}

	return json.Marshal(map[string]string(m))
}

func (m *StringMap) Scan(src any) error {
	if m == nil {
		return fmt.Errorf("StringMap.Scan called on a nil receiver")
	}

	if src == nil {
		*m = nil
		return nil
	}

	var data []byte
	switch value := src.(type) {
	case []byte:
		data = value
	case string:
		data = []byte(value)
	default:
		return fmt.Errorf("StringMap.Scan: unsupported source type %T", src)
	}

	var res map[string]string
	if err := json.Unmarshal(data, &res); err != nil {
		return fmt.Errorf("StringMap.Scan: failed to unmarshal JSON: %w", err)
	}

	*m = res
	return nil
}

func (h HTTPHeader) Value() (driver.Value, error) {
	if h == nil {
		return nil, nil
	}

	return json.Marshal(map[string][]string(h))
}

func (h *HTTPHeader) Scan(src any) error {
	if h == nil {
		return fmt.Errorf("HTTPHeader.Scan called on a nil receiver")
	}

	if src == nil {
		*h = nil
		return nil
	}

	var data []byte
	switch value := src.(type) {
	case []byte:
		data = value
	case string:
		data = []byte(value)
	default:
		return fmt.Errorf("HTTPHeader.Scan: unsupported source type %T", src)
	}

	var res map[string][]string
	if err := json.Unmarshal(data, &res); err != nil {
		return fmt.Errorf("HTTPHeader.Scan: failed to unmarshal JSON: %w", err)
	}

	*h = res
	return nil
}
