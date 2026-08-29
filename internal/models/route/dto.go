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

package route

type OrderField string

const (
	OrderFieldCreatedAt OrderField = "created_at"
	OrderFieldUpdatedAt OrderField = "updated_at"
	OrderFieldPath      OrderField = "path"
	OrderFieldTargetURL OrderField = "target_url"
	OrderFieldEnabled   OrderField = "enabled"
)

func (f OrderField) String() string {
	return string(f)
}

type GetRequest struct {
	ID   *string `param:"id" json:"-"`
	Path *string `param:"id" json:"-"`
}

type ListRequest struct {
	IDs        []string `query:"ids" json:"-"`
	PluginIDs  []string `query:"pids" json:"-"`
	Paths      []string `query:"paths" json:"-"`
	TargetURLs []string `query:"turls" json:"-"`
	AppIDs     []string `query:"app_ids" json:"-"`
	Enabled    *bool    `query:"enabled" json:"-"`

	OrderField     OrderField `query:"of" json:"-"`
	OrderDirection string     `query:"od" json:"-"`

	PageSize  int    `query:"ps" json:"-"`
	PageToken string `query:"pt" json:"-"`
}

type CreateRequest struct {
	Path      string  `json:"path"`
	TargetURL string  `json:"target_url"`
	AppID     *string `json:"app_id"`

	IdleConnTimeout       int `json:"idle_conn_timeout"`
	TLSHandshakeTimeout   int `json:"tls_handshake_timeout"`
	ExpectContinueTimeout int `json:"expect_continue_timeout"`

	MaxIdleCons           *int     `json:"max_idle_conns,omitempty"`
	MaxIdleConsPerHost    *int     `json:"max_idle_conns_per_host,omitempty"`
	MaxConsPerHost        *int     `json:"max_conns_per_host,omitempty"`
	ResponseHeaderTimeout *int     `json:"response_header_timeout"`
	AllowedMethods        []string `json:"allowed_methods,omitempty"`
}

type UpdateRequest struct {
	ID        string  `param:"id" json:"-"`
	Path      *string `json:"path,omitempty"`
	TargetURL *string `json:"target_url,omitempty"`
	AppID     *string `json:"app_id,omitempty"`

	IdleConnTimeout       *int `json:"idle_conn_timeout,omitempty"`
	TLSHandshakeTimeout   *int `json:"tls_handshake_timeout,omitempty"`
	ExpectContinueTimeout *int `json:"expect_continue_timeout,omitempty"`

	MaxIdleCons           *int     `json:"max_idle_conns,omitempty"`
	MaxIdleConsPerHost    *int     `json:"max_idle_conns_per_host,omitempty"`
	MaxConsPerHost        *int     `json:"max_conns_per_host,omitempty"`
	ResponseHeaderTimeout *int     `json:"response_header_timeout"`
	AllowedMethods        []string `json:"allowed_methods,omitempty"`
}

type IDRequest struct {
	ID string `param:"id" json:"-"`
}
