// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
)

// formMiddleware converts application/x-www-form-urlencoded request
// bodies (as sent by git-pw) to JSON before huma parses them. Values are
// typed according to the operation's JSON request body schema.
func formMiddleware(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		ct, _, _ := mime.ParseMediaType(ctx.Header("Content-Type"))
		op := ctx.Operation()
		if ct != "application/x-www-form-urlencoded" || op.RequestBody == nil {
			next(ctx)
			return
		}
		media := op.RequestBody.Content["application/json"]
		if media == nil || media.Schema == nil {
			next(ctx)
			return
		}
		schema := media.Schema
		if schema.Ref != "" {
			schema = api.OpenAPI().Components.Schemas.SchemaFromRef(schema.Ref)
		}

		r, _ := humachi.Unwrap(ctx)
		if err := r.ParseForm(); err != nil {
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, "invalid form body", err)
			return
		}
		body := make(map[string]any, len(r.PostForm))
		for key, vals := range r.PostForm {
			body[key] = formValue(schema.Properties[key], vals)
		}
		data, err := json.Marshal(body)
		if err != nil {
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, "invalid form body", err)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		r.ContentLength = int64(len(data))
		r.Header.Set("Content-Type", "application/json")
		next(ctx)
	}
}

// formValue converts form values to the type expected by schema. Values
// that cannot be converted are passed as strings and left for huma to
// reject.
func formValue(schema *huma.Schema, vals []string) any {
	if schema != nil && schema.Type == huma.TypeArray {
		out := make([]any, len(vals))
		for i, v := range vals {
			out[i] = formScalar(schema.Items, v)
		}
		return out
	}
	return formScalar(schema, vals[len(vals)-1])
}

func formScalar(schema *huma.Schema, v string) any {
	if schema == nil {
		return v
	}
	switch schema.Type {
	case huma.TypeBoolean:
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	case huma.TypeInteger:
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return v
}
