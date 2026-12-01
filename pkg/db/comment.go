// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package db

func (q *Queries) CanEditPatchComment(user *User, patch *Patch, comment *PatchComment) bool {
	return q.CanEditPatch(user, patch) || q.IsPersonUser(comment.SubmitterID, user)
}

func (q *Queries) CanEditCoverComment(user *User, cover *Cover, comment *CoverComment) bool {
	return user != nil && (q.IsMaintainer(user, cover.ProjectID) ||
		q.IsPersonUser(cover.SubmitterID, user) || q.IsPersonUser(comment.SubmitterID, user))
}

func (q *Queries) GetPatchCommentByID(id int) (*PatchComment, error) {
	var c PatchComment
	err := q.Select(&c).
		Where("id = ?", id).
		Scan(q.Ctx)
	return &c, err
}

func (q *Queries) GetCoverCommentByID(id int) (*CoverComment, error) {
	var c CoverComment
	err := q.Select(&c).
		Where("id = ?", id).
		Scan(q.Ctx)
	return &c, err
}

func (q *Queries) ListPatchComments(patchID int) ([]PatchComment, error) {
	var comments []PatchComment
	err := q.Select(&comments).
		Relation("Submitter").
		Where("patch_id = ?", patchID).
		OrderExpr("date ASC").
		Scan(q.Ctx)
	return comments, err
}

func (q *Queries) ListCoverComments(coverID int) ([]CoverComment, error) {
	var comments []CoverComment
	err := q.Select(&comments).
		Relation("Submitter").
		Where("cover_id = ?", coverID).
		OrderExpr("date ASC").
		Scan(q.Ctx)
	return comments, err
}

func (q *Queries) CreatePatchComment(c *PatchComment) error {
	return q.DB.NewInsert().Model(c).
		On("CONFLICT (msgid, patch_id) DO NOTHING").
		Returning("*").
		Scan(q.Ctx)
}

func (q *Queries) CreateCoverComment(c *CoverComment) error {
	return q.DB.NewInsert().Model(c).
		On("CONFLICT (msgid, cover_id) DO NOTHING").
		Returning("*").
		Scan(q.Ctx)
}
