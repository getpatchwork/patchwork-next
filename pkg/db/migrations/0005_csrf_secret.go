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

type csrfSecret0005 struct {
	bun.BaseModel `bun:"table:csrf_secret"`
	ID            int    `bun:"id,pk"`
	Key           []byte `bun:"key,notnull"`
}

func init() {
	Register(up0005, down0005)
}

func up0005(ctx context.Context, tx bun.Tx) error {
	_, err := tx.NewCreateTable().Model((*csrfSecret0005)(nil)).Exec(ctx)
	return err
}

func down0005(ctx context.Context, tx bun.Tx) error {
	_, err := tx.NewDropTable().Model((*csrfSecret0005)(nil)).Exec(ctx)
	return err
}
