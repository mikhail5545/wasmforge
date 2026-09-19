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

package config

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	UpdateCommand struct {
		ListenPort        patch.Optional[int]
		ReadHeaderTimeout patch.Optional[int]

		TLSMaterialID patch.Optional[uuid.UUID]
		TLSEnabled    patch.Optional[bool]
	}
)

func (c UpdateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ListenPort, validation.By(validationutil.ValidateOptional[int](validation.Min(1), validation.Max(65535)))),
		validation.Field(&c.ReadHeaderTimeout, validation.By(validationutil.ValidateOptional[int](validation.Min(1)))),
		validation.Field(&c.TLSMaterialID, validation.By(validationutil.ValidateOptional[uuid.UUID](validation.By(validationutil.ValidateUUIDv7)))),
	)
}
