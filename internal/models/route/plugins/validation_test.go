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

package plugins

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCreateRequestValidateVersionConstraint(t *testing.T) {
	req := CreateRequest{
		RouteID:           "01983a0a-74d6-76af-a377-56f8a6f14512",
		PluginID:          "01983a0a-74d6-76af-a377-56f8a6f14513",
		VersionConstraint: "^1.2",
		ExecutionOrder:    1,
	}
	require.NoError(t, req.Validate())

	req.VersionConstraint = "invalid-constraint"
	require.Error(t, req.Validate())
}

func TestUpdateRequestValidateVersionConstraint(t *testing.T) {
	req := UpdateRequest{
		ID:                "01983a0a-74d6-76af-a377-56f8a6f14514",
		VersionConstraint: ptr("^2.0"),
	}
	require.NoError(t, req.Validate())

	req.VersionConstraint = ptr("nope")
	require.Error(t, req.Validate())
}

func ptr[T any](v T) *T {
	return &v
}
