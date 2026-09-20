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

package generic

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"
)

func Handle[A any, B any, C any](
	c *echo.Context,
	toCmdFn func(A) (B, error),
	svcFn func(context.Context, B) (*C, error),
	status int,
	resKey string,
) error {
	var req A
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	cmd, err := toCmdFn(req)
	if err != nil {
		return err
	}
	res, err := svcFn(c.Request().Context(), cmd)
	if err != nil {
		return err
	}
	return c.JSON(status, map[string]any{resKey: res})
}

func HandleList[A any, B any, C any](
	c *echo.Context,
	toCmdFn func(A) (B, error),
	svcFn func(context.Context, B) ([]*C, string, error),
	status int,
	resKey string,
) error {
	var req A
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	cmd, err := toCmdFn(req)
	if err != nil {
		return err
	}
	res, nextPageToken, err := svcFn(c.Request().Context(), cmd)
	if err != nil {
		return err
	}
	return c.JSON(status, map[string]any{resKey: res, "nextPageToken": nextPageToken})
}

func HandleEmptyResponse[A any, B any](
	c *echo.Context,
	toCmdFn func(A) (B, error),
	svcFn func(context.Context, B) error,
	status int,
) error {
	var req A
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	cmd, err := toCmdFn(req)
	if err != nil {
		return err
	}
	if err := svcFn(c.Request().Context(), cmd); err != nil {
		return err
	}
	return c.NoContent(status)
}
