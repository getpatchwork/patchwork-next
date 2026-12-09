// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package db

import (
	"context"
	"os"

	"github.com/getpatchwork/patchwork/cmd/pw/pw"
	"github.com/getpatchwork/patchwork/pkg/db"
)

type ExportCmd struct {
	Dialect string `help:"Target dialect. Detected from the database URL by default." enum:"auto,postgres,mysql,sqlite" default:"auto"`
	Verbose bool   `short:"v" help:"Also print source queries on stderr."`
}

func (c *ExportCmd) Run(ctx context.Context) error {
	return db.Export(ctx, pw.GetDB(ctx), os.Stdout, db.ExportOptions{
		Dialect:     c.Dialect,
		EventMaxAge: pw.GetConfig(ctx).Database.EventMaxAge.Duration(),
		Progress:    os.Stderr,
		Verbose:     c.Verbose,
	})
}
