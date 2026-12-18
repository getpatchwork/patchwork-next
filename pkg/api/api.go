// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package api

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/uptrace/bun"

	"github.com/getpatchwork/patchwork/pkg/config"
	"github.com/getpatchwork/patchwork/pkg/db"
)

var authRequired = []map[string][]string{{"bearer": {}}}

type PageParams struct {
	Page    int `query:"page" minimum:"1" default:"1" doc:"Page number"`
	PerPage int `query:"per_page" minimum:"1" doc:"Results per page"`
}

func (p PageParams) offsetPage(cfg *config.Config) (int64, int64) {
	perPage := p.PerPage
	if perPage < 1 {
		perPage = cfg.Http.ApiPageSize
	}
	if perPage > cfg.Http.ApiPageMax {
		perPage = cfg.Http.ApiPageMax
	}
	offset := (p.Page - 1) * perPage

	return int64(offset), int64(perPage)
}

// DateParam is a date query parameter. Dates without a time zone offset
// are taken as UTC.
type DateParam struct {
	time.Time
}

var dateParamLayouts = []string{
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

func (d *DateParam) UnmarshalText(b []byte) error {
	for _, layout := range dateParamLayouts {
		if t, err := time.Parse(layout, string(b)); err == nil {
			d.Time = t.UTC()
			return nil
		}
	}
	return fmt.Errorf("invalid date %q", b)
}

func (DateParam) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeString}
}

// BoolParam is an optional boolean, usable as a query parameter or as a
// JSON body field. On top of JSON booleans, it accepts the strings
// supported by patchwork 3.x, which pwclient relies on.
type BoolParam struct {
	sql.NullBool
}

func (b *BoolParam) UnmarshalText(text []byte) error {
	v := strings.ToLower(string(text))
	switch v {
	case "":
		return nil
	case "y", "yes", "on":
		v = "true"
	case "n", "no", "off":
		v = "false"
	}
	value, err := strconv.ParseBool(v)
	if err != nil {
		return fmt.Errorf("invalid boolean %q", text)
	}
	b.Bool, b.Valid = value, true
	return nil
}

func (b *BoolParam) UnmarshalJSON(data []byte) error {
	return b.UnmarshalText(bytes.Trim(data, `"`))
}

func (BoolParam) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{AnyOf: []*huma.Schema{
		{Type: huma.TypeBoolean},
		{Type: huma.TypeString},
	}}
}

type SearchParams struct {
	Q     string `query:"q" doc:"Search term"`
	Order string `query:"order" doc:"Ordering field"`
}

// orderExpr returns an ORDER BY expression for the requested order: a
// field name, prefixed with "-" for descending order. Fields that are not
// listed in fields are ignored and def is returned. Rows with equal values
// are ordered by id in the same direction to keep pagination stable.
func (p SearchParams) orderExpr(table, def string, fields ...string) string {
	field, desc := strings.CutPrefix(p.Order, "-")
	if !slices.Contains(fields, field) {
		return def
	}
	dir := " ASC"
	if desc {
		dir = " DESC"
	}
	expr := table + "." + field + dir
	if field != "id" {
		expr += ", " + table + ".id" + dir
	}
	return expr
}

// ctxKey is an unexported type used as key for context.WithValue.
// Using a dedicated type prevents collisions with context keys from
// other packages, even if the underlying integer values are the same.
type ctxKey int

const (
	// httpRequestKey stores the original *http.Request so that huma
	// handlers (which only receive context.Context) can access it to
	// build absolute URLs.
	httpRequestKey ctxKey = iota
	// apiVersionKey stores the parsed API version (e.g. 1.4) so that
	// handlers and the response transformer know which version the
	// client requested.
	apiVersionKey
	// authUserKey stores the *db.User set by the auth middleware when
	// a valid token is present in the request.
	authUserKey
)

func setRequest(ctx context.Context, r *http.Request) context.Context {
	return context.WithValue(ctx, httpRequestKey, r)
}

func getRequest(ctx context.Context) *http.Request {
	r, _ := ctx.Value(httpRequestKey).(*http.Request)
	return r
}

func getVersion(ctx context.Context) apiVersion {
	v, _ := ctx.Value(apiVersionKey).(apiVersion)
	return v
}

func setAuthUser(ctx context.Context, user *db.User) context.Context {
	return context.WithValue(ctx, authUserKey, user)
}

func getAuthUser(ctx context.Context) *db.User {
	u, _ := ctx.Value(authUserKey).(*db.User)
	return u
}

var supportedVersions = []apiVersion{
	{1, 0}, {1, 1}, {1, 2}, {1, 3}, {1, 4},
}

type handler struct {
	cfg *config.Config
	db  *bun.DB
}

var (
	AuthRequiredErr = huma.Error401Unauthorized("Authentication required.")
	ForbiddenErr    = huma.Error403Forbidden("You do not have permission to perform this action.")
)

func (h *handler) requireUser(ctx context.Context) (*db.User, error) {
	user := getAuthUser(ctx)
	if user == nil {
		return nil, AuthRequiredErr
	}
	return user, nil
}

func (h *handler) requireMaintainer(ctx context.Context, projectID int) (*db.User, error) {
	user := getAuthUser(ctx)
	if user == nil {
		return nil, AuthRequiredErr
	}
	if !db.GetQueries(ctx).IsMaintainer(user, projectID) {
		return nil, ForbiddenErr
	}
	return user, nil
}

func (h *handler) apiBase(ctx context.Context) string {
	ver := getVersion(ctx)
	if h.cfg.Http.BaseURL != "" {
		return fmt.Sprintf("%s/api/%d.%d",
			strings.TrimRight(h.cfg.Http.BaseURL, "/"),
			ver.Major, ver.Minor)
	}
	r := getRequest(ctx)
	if r == nil {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if fwd := r.Header.Get("X-Forwarded-Proto"); fwd != "" {
		scheme = fwd
	}
	return fmt.Sprintf("%s://%s/api/%d.%d",
		scheme, r.Host, ver.Major, ver.Minor)
}

type IndexOutput struct {
	Body struct {
		Patches  string `json:"patches" format:"uri"`
		Covers   string `json:"covers" format:"uri"`
		Series   string `json:"series" format:"uri"`
		Projects string `json:"projects" format:"uri"`
		People   string `json:"people" format:"uri"`
		Users    string `json:"users" format:"uri"`
		Events   string `json:"events" format:"uri"`
		Bundles  string `json:"bundles" format:"uri"`
	}
}

func registerIndexRoute(api huma.API, h *handler, prefix string, mw huma.Middlewares) {
	huma.Register(api, huma.Operation{
		Method:      http.MethodGet,
		Path:        prefix,
		OperationID: fmt.Sprintf("api-index-v%s", prefix[5:]),
		Middlewares: mw,
	}, func(ctx context.Context, _ *struct{}) (*IndexOutput, error) {
		base := h.apiBase(ctx)
		out := &IndexOutput{}
		out.Body.Patches = base + "/patches/"
		out.Body.Covers = base + "/covers/"
		out.Body.Series = base + "/series/"
		out.Body.Projects = base + "/projects/"
		out.Body.People = base + "/people/"
		out.Body.Users = base + "/users/"
		out.Body.Events = base + "/events/"
		out.Body.Bundles = base + "/bundles/"
		return out, nil
	})
}

func versionTransformer(ctx huma.Context, status string, v any) (any, error) {
	ver := getVersion(ctx.Context())
	return stripVersionedFields(v, ver), nil
}

// unversionedMiddleware serves unversioned paths with the latest API
// version. Redirecting is not an option: some clients (e.g. pwclient) do
// not follow redirects of POST and PATCH requests.
func unversionedMiddleware(next http.Handler) http.Handler {
	latest := supportedVersions[len(supportedVersions)-1]
	prefix := fmt.Sprintf("/api/%d.%d/", latest.Major, latest.Minor)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, "/api/")
		resource, _, _ := strings.Cut(rest, "/")
		// Versions and OpenAPI files have a dot in their name.
		if !ok || resource == "" || resource == "docs" || resource == "schemas" ||
			strings.Contains(resource, ".") {
			next.ServeHTTP(w, r)
			return
		}
		u := *r.URL
		u.Path = prefix + rest
		u.RawPath = ""
		r = r.WithContext(r.Context())
		r.URL = &u
		chi.RouteContext(r.Context()).RoutePath = u.Path
		next.ServeHTTP(w, r)
	})
}

func NewRouter(cfg *config.Config, database *bun.DB, bus db.EventBus) chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(unversionedMiddleware)
	r.Use(middleware.StripSlashes)
	r.Use(db.Middleware(database, bus))

	h := &handler{cfg: cfg, db: database}

	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(setRequest(r.Context(), r)))
		})
	})
	r.Use(authMiddleware(database))

	config := huma.DefaultConfig("Patchwork API", "1.4")
	config.Info.Description = "REST API for the Patchwork patch tracking system."
	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearer": {
			Type:   "http",
			Scheme: "bearer",
			Description: "API token generated from [your user profile](/user). " +
				"The legacy `Token` scheme is also accepted.",
		},
	}
	config.DocsPath = "/api/docs"
	config.OpenAPIPath = "/api/openapi"
	config.SchemasPath = "/api/schemas"
	config.Transformers = append(
		config.Transformers, versionTransformer,
	)
	apiPageMax := float64(cfg.Http.ApiPageMax)
	config.OnAddOperation = append(
		config.OnAddOperation,
		func(_ *huma.OpenAPI, op *huma.Operation) {
			for _, p := range op.Parameters {
				if p.Name != "per_page" || p.In != "query" {
					continue
				}
				if p.Schema != nil {
					p.Schema.Default = cfg.Http.ApiPageSize
					p.Schema.Maximum = &apiPageMax
				}
			}
		},
	)
	api := humachi.New(r, config)

	versionMiddleware := func(ver apiVersion) func(huma.Context, func(huma.Context)) {
		return func(ctx huma.Context, next func(huma.Context)) {
			ctx = huma.WithValue(ctx, apiVersionKey, ver)
			next(ctx)
		}
	}

	for _, ver := range supportedVersions {
		prefix := fmt.Sprintf("/api/%d.%d", ver.Major, ver.Minor)
		mw := huma.Middlewares{versionMiddleware(ver), formMiddleware(api)}

		registerIndexRoute(api, h, prefix, mw)
		registerProjectRoutes(api, h, prefix, mw)
		registerPatchRoutes(api, h, prefix, mw)
		registerCoverRoutes(api, h, prefix, mw)
		registerCommentRoutes(api, h, prefix, mw)
		registerCheckRoutes(api, h, prefix, mw)
		registerSeriesRoutes(api, h, prefix, mw)
		registerPeopleRoutes(api, h, prefix, mw)
		registerUserRoutes(api, h, prefix, mw)
		registerBundleRoutes(api, h, prefix, mw)
		registerWebhookRoutes(api, h, prefix, mw)
		registerEventRoutes(api, h, prefix, mw)

		r.Get(prefix+"/patches/{id}/mbox", h.patchMbox)
		r.Get(prefix+"/patches/{id}/raw", h.patchRaw)
		r.Get(prefix+"/covers/{id}/mbox", h.coverMbox)
		r.Get(prefix+"/series/{id}/mbox", h.seriesMbox)
		r.Get(prefix+"/bundles/{id}/mbox", h.bundleMbox)
	}

	return r
}
