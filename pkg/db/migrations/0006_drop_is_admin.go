// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

// FROZEN MIGRATION — do not modify. Changes go in a new migration file.

package migrations

import (
	"context"

	"github.com/uptrace/bun"
)

func init() {
	Register(up0006, down0006)
}

func up0006(ctx context.Context, tx bun.Tx) error {
	_, err := tx.NewDropColumn().
		Table("auth_user").
		Column("is_admin").
		Exec(ctx)
	return err
}

func down0006(ctx context.Context, tx bun.Tx) error {
	_, err := tx.NewAddColumn().
		Table("auth_user").
		ColumnExpr("is_admin BOOLEAN NOT NULL DEFAULT false").
		Exec(ctx)
	return err
}
