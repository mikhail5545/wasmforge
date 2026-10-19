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

package validation

import (
	"fmt"
	"regexp"
	"time"

	semver "github.com/Masterminds/semver/v3"
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"github.com/gosimple/slug"
)

var (
	// pathRegexp matches strings that start with a forward slash and can contain any characters after it.
	pathRegexp = regexp.MustCompile("^/.*$")
	// wasmFilenameRegexp matches strings that consist of a valid filename (letters, numbers, underscores, or hyphens) followed by the .wasm extension.
	wasmFilenameRegexp = regexp.MustCompile(`^([a-zA-Z0-9_-]+)\.(wasm)$`)
	pluginNameRegexp   = regexp.MustCompile(`^[a-z0-9]+(?:_[&?a-z0-9]+)*$`)
	semverRegexp       = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*))*))?(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)
)

func composeRules(required bool, additional ...validation.Rule) []validation.Rule {
	rules := additional
	if required {
		rules = append([]validation.Rule{validation.Required}, rules...)
	}
	return rules
}

func ExtractValue[T any](dest *T, value any) error {
	if value == nil {
		return nil
	}
	switch v := value.(type) {
	case T:
		*dest = v
	case *T:
		if v == nil {
			return nil
		}
		*dest = *v
	default:
		return fmt.Errorf("must be a %T or *%T", *dest, *dest)
	}
	return nil
}

func IsValidTimeAfterNow(value any, minGap time.Duration) error {
	var t time.Time
	if err := ExtractValue(&t, value); err != nil {
		return err
	}
	if t.IsZero() {
		return fmt.Errorf("time is zero")
	}
	if t.Before(time.Now().Add(-minGap)) {
		return fmt.Errorf("time is out of range")
	}
	return nil
}

func isValidStringUUIDv7(strID string) error {
	if strID == "" {
		return nil // empty value is allowed
	}
	uid, err := uuid.Parse(strID)
	if err != nil {
		return fmt.Errorf("must be a valid UUIDv7: %w", err)
	}
	if uid.Version() != uuid.Version(7) {
		return fmt.Errorf("must be a valid UUIDv7")
	}
	return nil
}

func IsValidUUIDv7(value any) error {
	if value == nil {
		return nil
	}
	var strID string
	var uuidVal uuid.UUID
	strErr := ExtractValue(&strID, value)
	uuidErr := ExtractValue(&uuidVal, value)
	if strErr != nil && uuidErr != nil {
		return fmt.Errorf("must be a string UUIDv7 or uuid.UUID: %v; %v", strErr, uuidErr)
	}
	if strErr == nil {
		return isValidStringUUIDv7(strID)
	}
	if uuidVal == uuid.Nil {
		return nil
	}
	if uuidVal.Version() != uuid.Version(7) {
		return fmt.Errorf("must be a valid UUIDv7")
	}
	return nil
}

func ValidatePath(value any) error {
	if value == nil {
		return nil
	}
	var path string
	if err := ExtractValue(&path, value); err != nil {
		return fmt.Errorf("must be a string: %w", err)
	}
	if !pathRegexp.MatchString(path) {
		return fmt.Errorf("must start with '/'")
	}
	return nil
}

func IsValidWasmFilename(value any) error {
	if value == nil {
		return nil
	}
	var filename string
	if err := ExtractValue(&filename, value); err != nil {
		return fmt.Errorf("must be a string: %w", err)
	}
	if filename == "" {
		return nil // empty value is allowed
	}
	if !wasmFilenameRegexp.MatchString(filename) {
		return fmt.Errorf("must match the pattern 'name.wasm' where name can contain letters, numbers, underscores, or hyphens")
	}
	return nil
}

func IsValidPluginName(value any) error {
	if value == nil {
		return nil
	}
	var name string
	if err := ExtractValue(&name, value); err != nil {
		return fmt.Errorf("must be a string: %w", err)
	}
	if name == "" {
		return nil // empty value is allowed
	}
	if !pluginNameRegexp.MatchString(name) {
		return fmt.Errorf("must match the pattern 'name' or 'name_part1_name_part2' where name and parts can contain lowercase letters, numbers, and underscores")
	}
	return nil
}

func ValidateSemver(value any) error {
	if value == nil {
		return nil
	}
	var version string
	if err := ExtractValue(&version, value); err != nil {
		return fmt.Errorf("must be a string: %w", err)
	}
	if version == "" {
		return nil
	}
	if _, err := semver.StrictNewVersion(version); err != nil {
		return fmt.Errorf("must be a valid semantic version")
	}
	return nil
}

func ValidateSemverConstraint(value any) error {
	if value == nil {
		return nil
	}
	var constraint string
	if err := ExtractValue(&constraint, value); err != nil {
		return fmt.Errorf("must be a string: %w", err)
	}
	if constraint == "" {
		return nil
	}
	if _, err := semver.NewConstraint(constraint); err != nil {
		return fmt.Errorf("must be a valid semantic version constraint")
	}
	return nil
}

func ValidateUUIDv7(value any) error {
	if value == nil {
		return nil
	}
	var id uuid.UUID
	if err := ExtractValue(&id, value); err != nil {
		return err
	}
	if id == uuid.Nil {
		return nil
	}
	if id.Version() != uuid.Version(7) {
		return fmt.Errorf("must be a valid UUIDv7")
	}
	return nil
}

func ValidateSlug(value any) error {
	var s string
	if err := ExtractValue(&s, value); err != nil {
		return err
	}
	if s == "" {
		return nil
	}
	if !slug.IsSlug(s) {
		return fmt.Errorf("must be a valid slug")
	}
	return nil
}

// UUIDRule returns the ozzo-validation rules for a UUID.
func UUIDRule(required bool) []validation.Rule {
	return composeRules(required, validation.By(IsValidUUIDv7))
}

func PathRule(required bool) []validation.Rule {
	return composeRules(required, validation.Length(2, 512), validation.By(ValidatePath))
}

func WasmFilenameRule(required bool) []validation.Rule {
	return composeRules(required, validation.By(IsValidWasmFilename))
}

func PluginNameRule(required bool) []validation.Rule {
	return composeRules(required, validation.By(IsValidPluginName))
}

func SemverConstraintRule(required bool) []validation.Rule {
	return composeRules(required, validation.By(ValidateSemverConstraint))
}

func SlugRule(required bool) []validation.Rule {
	return composeRules(required, validation.Length(2, 150), validation.By(ValidateSlug))
}
