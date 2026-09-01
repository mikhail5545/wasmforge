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

package key

import "fmt"

type PrivateKeyUnavailableError struct{ KID string }

func (e *PrivateKeyUnavailableError) Error() string {
	return fmt.Sprintf("private key is unavailable for KID %q", e.KID)
}

func NewPrivateKeyUnavailableError(kid string) error {
	return &PrivateKeyUnavailableError{KID: kid}
}

type AlgorithmMismatchError struct {
	KID       string
	Algorithm string
	Family    string
}

func (e *AlgorithmMismatchError) Error() string {
	return fmt.Sprintf("algorithm %q is incompatible with %s key material for KID %q", e.Algorithm, e.Family, e.KID)
}

func NewAlgorithmMismatchError(kid, algorithm, family string) error {
	return &AlgorithmMismatchError{KID: kid, Algorithm: algorithm, Family: family}
}
