// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/events"
	"github.com/getpatchwork/patchwork/pkg/log"
)

func registerWebhookRoutes(api huma.API, h *handler, prefix string, mw huma.Middlewares) {
	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: prefix + "/projects/{projectID}/webhooks",
		OperationID: fmt.Sprintf("list-webhooks-v%s", prefix[5:]),
		Security:    authRequired,
		Middlewares: mw,
	}, h.ListWebhooks)
	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: prefix + "/projects/{projectID}/webhooks/{webhookID}",
		OperationID: fmt.Sprintf("get-webhook-v%s", prefix[5:]),
		Security:    authRequired,
		Middlewares: mw,
	}, h.GetWebhook)
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: prefix + "/projects/{projectID}/webhooks",
		OperationID:   fmt.Sprintf("create-webhook-v%s", prefix[5:]),
		DefaultStatus: 201,
		Security:      authRequired,
		Middlewares:   mw,
	}, h.CreateWebhook)
	huma.Register(api, huma.Operation{
		Method: http.MethodPatch, Path: prefix + "/projects/{projectID}/webhooks/{webhookID}",
		OperationID: fmt.Sprintf("update-webhook-v%s", prefix[5:]),
		Security:    authRequired,
		Middlewares: mw,
	}, h.UpdateWebhook)
	huma.Register(api, huma.Operation{
		Method: http.MethodDelete, Path: prefix + "/projects/{projectID}/webhooks/{webhookID}",
		OperationID:   fmt.Sprintf("delete-webhook-v%s", prefix[5:]),
		DefaultStatus: 204,
		Security:      authRequired,
		Middlewares:   mw,
	}, h.DeleteWebhook)
}

type ListWebhooksInput struct {
	PageParams
	ProjectID int `path:"projectID" doc:"Project ID"`
}

type ListWebhooksOutput struct {
	Link string            `header:"Link" doc:"Pagination links"`
	Body []WebhookResponse `json:"body"`
}

func (h *handler) ListWebhooks(
	ctx context.Context, input *ListWebhooksInput,
) (*ListWebhooksOutput, error) {
	if _, err := h.requireMaintainer(ctx, input.ProjectID); err != nil {
		return nil, err
	}

	base := h.apiBase(ctx)

	offset, perPage := input.offsetPage(h.cfg)

	sq := db.GetQueries(ctx).Select((*db.Webhook)(nil)).
		Where("project_id = ?", input.ProjectID)

	total, err := sq.Count(ctx)
	if err != nil {
		log.Errorf("count webhooks: %v", err)
		return nil, huma.Error500InternalServerError("Internal error.")
	}

	var hooks []db.Webhook
	if err := sq.OrderExpr("id ASC").Offset(offset).Limit(perPage).Scan(ctx, &hooks); err != nil {
		log.Errorf("list webhooks: %v", err)
		return nil, huma.Error500InternalServerError("Internal error.")
	}

	resp := &ListWebhooksOutput{
		Link: buildLinkHeader(ctx, input.Page, perPage, total),
		Body: make([]WebhookResponse, len(hooks)),
	}
	for i := range hooks {
		resp.Body[i] = webhookToResponse(&hooks[i], input.ProjectID, base)
	}
	return resp, nil
}

type GetWebhookInput struct {
	ProjectID int `path:"projectID" doc:"Project ID"`
	WebhookID int `path:"webhookID" doc:"Webhook ID"`
}

type GetWebhookOutput struct {
	Body WebhookResponse
}

func (h *handler) GetWebhook(
	ctx context.Context, input *GetWebhookInput,
) (*GetWebhookOutput, error) {
	if _, err := h.requireMaintainer(ctx, input.ProjectID); err != nil {
		return nil, err
	}

	q := db.GetQueries(ctx)
	base := h.apiBase(ctx)

	var hook db.Webhook
	if err := q.Select(&hook).
		Where("id = ?", input.WebhookID).
		Where("project_id = ?", input.ProjectID).
		Scan(ctx); err != nil {
		return nil, huma.Error404NotFound("Not found.")
	}

	return &GetWebhookOutput{
		Body: webhookToResponse(&hook, input.ProjectID, base),
	}, nil
}

type CreateWebhookInput struct {
	ProjectID int               `path:"projectID" doc:"Project ID"`
	Body      WebhookCreateBody `json:"body"`
}

func (h *handler) CreateWebhook(
	ctx context.Context, input *CreateWebhookInput,
) (*GetWebhookOutput, error) {
	user, err := h.requireMaintainer(ctx, input.ProjectID)
	if err != nil {
		return nil, err
	}

	body := &input.Body
	eventList := body.Events
	if eventList == "" {
		eventList = "*"
	}
	if err := db.ValidateEvents(eventList); err != nil {
		return nil, huma.Error400BadRequest("Invalid event category.")
	}
	if err := events.ValidateWebhookURL(ctx, body.URL); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}

	active := true
	if body.Active != nil {
		active = *body.Active
	}

	hook := db.Webhook{
		ProjectID: input.ProjectID,
		URL:       body.URL,
		Secret:    body.Secret,
		Events:    eventList,
		Active:    active,
		CreatorID: user.ID,
		Created:   time.Now(),
	}
	if err := db.New(ctx, h.db).Insert(&hook); err != nil {
		return nil, huma.Error400BadRequest("Webhook creation failed.")
	}

	base := h.apiBase(ctx)
	return &GetWebhookOutput{
		Body: webhookToResponse(&hook, input.ProjectID, base),
	}, nil
}

type UpdateWebhookInput struct {
	ProjectID int               `path:"projectID" doc:"Project ID"`
	WebhookID int               `path:"webhookID" doc:"Webhook ID"`
	Body      WebhookUpdateBody `json:"body"`
}

func (h *handler) UpdateWebhook(
	ctx context.Context, input *UpdateWebhookInput,
) (*GetWebhookOutput, error) {
	if _, err := h.requireMaintainer(ctx, input.ProjectID); err != nil {
		return nil, err
	}

	q := db.GetQueries(ctx)
	var hook db.Webhook
	if err := q.Select(&hook).
		Where("id = ?", input.WebhookID).
		Where("project_id = ?", input.ProjectID).
		Scan(ctx); err != nil {
		return nil, huma.Error404NotFound("Not found.")
	}

	body := &input.Body
	if body.URL != nil {
		if err := events.ValidateWebhookURL(ctx, *body.URL); err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
	}
	uq := q.Update(&hook).Where("id = ?", input.WebhookID)
	if body.URL != nil {
		uq = uq.Set("url = ?", *body.URL)
	}
	if body.Secret != nil {
		uq = uq.Set("secret = ?", *body.Secret)
	}
	if body.Events != nil {
		uq = uq.Set("events = ?", *body.Events)
	}
	if body.Active != nil {
		uq = uq.Set("active = ?", *body.Active)
	}
	if _, err := uq.Exec(ctx); err != nil {
		return nil, huma.Error400BadRequest("Update failed.")
	}

	if err := q.Select(&hook).Where("id = ?", input.WebhookID).Scan(ctx); err != nil {
		log.Errorf("get webhook: %v", err)
		return nil, huma.Error500InternalServerError("Internal error.")
	}

	base := h.apiBase(ctx)
	return &GetWebhookOutput{
		Body: webhookToResponse(&hook, input.ProjectID, base),
	}, nil
}

type DeleteWebhookInput struct {
	ProjectID int `path:"projectID" doc:"Project ID"`
	WebhookID int `path:"webhookID" doc:"Webhook ID"`
}

type DeleteWebhookOutput struct{}

func (h *handler) DeleteWebhook(
	ctx context.Context, input *DeleteWebhookInput,
) (*DeleteWebhookOutput, error) {
	if _, err := h.requireMaintainer(ctx, input.ProjectID); err != nil {
		return nil, err
	}

	q := db.GetQueries(ctx)
	if _, err := q.Delete((*db.Webhook)(nil)).
		Where("id = ?", input.WebhookID).
		Where("project_id = ?", input.ProjectID).
		Exec(ctx); err != nil {
		return nil, huma.Error400BadRequest("Delete failed.")
	}

	return nil, nil
}

func webhookToResponse(w *db.Webhook, _ int, _ string) WebhookResponse {
	return WebhookResponse{
		ID:      w.ID,
		URL:     w.URL,
		Events:  w.Events,
		Active:  w.Active,
		Created: w.Created.UTC(),
	}
}
