// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package admin

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/getpatchwork/patchwork/cmd/pw/pw"
	"github.com/getpatchwork/patchwork/pkg/db"
)

type PatchCmd struct {
	Delete PatchDeleteCmd `cmd:"" help:"Delete a patch."`
}

type CoverCmd struct {
	Delete CoverDeleteCmd `cmd:"" help:"Delete a cover letter."`
}

type SeriesCmd struct {
	Delete SeriesDeleteCmd `cmd:"" help:"Delete a series."`
}

type PatchCommentCmd struct {
	Delete PatchCommentDeleteCmd `cmd:"" help:"Delete a patch comment."`
}

type CoverCommentCmd struct {
	Delete CoverCommentDeleteCmd `cmd:"" help:"Delete a cover comment."`
}

type PersonCmd struct {
	Delete PersonDeleteCmd `cmd:"" help:"Delete a person."`
}

type PatchDeleteCmd struct {
	Force bool `short:"f" help:"Skip confirmation."`
	ID    int  `arg:"" help:"Patch ID to delete."`
}

func (c *PatchDeleteCmd) Run(ctx context.Context) error {
	return deleteSubmission(ctx, &db.Patch{}, c.ID, "patch", c.Force)
}

type CoverDeleteCmd struct {
	Force bool `short:"f" help:"Skip confirmation."`
	ID    int  `arg:"" help:"Cover ID to delete."`
}

func (c *CoverDeleteCmd) Run(ctx context.Context) error {
	return deleteSubmission(ctx, &db.Cover{}, c.ID, "cover", c.Force)
}

type SeriesDeleteCmd struct {
	Force bool `short:"f" help:"Skip confirmation."`
	ID    int  `arg:"" help:"Series ID to delete."`
}

func (c *SeriesDeleteCmd) Run(ctx context.Context) error {
	return deleteSubmission(ctx, &db.Series{}, c.ID, "series", c.Force)
}

type PatchCommentDeleteCmd struct {
	Force bool `short:"f" help:"Skip confirmation."`
	ID    int  `arg:"" help:"Patch comment ID to delete."`
}

func (c *PatchCommentDeleteCmd) Run(ctx context.Context) error {
	return deleteSubmission(ctx, &db.PatchComment{}, c.ID, "patch comment", c.Force)
}

type CoverCommentDeleteCmd struct {
	Force bool `short:"f" help:"Skip confirmation."`
	ID    int  `arg:"" help:"Cover comment ID to delete."`
}

func (c *CoverCommentDeleteCmd) Run(ctx context.Context) error {
	return deleteSubmission(ctx, &db.CoverComment{}, c.ID, "cover comment", c.Force)
}

type PersonDeleteCmd struct {
	Force bool `short:"f" help:"Skip confirmation."`
	ID    int  `arg:"" help:"Person ID to delete."`
}

func (c *PersonDeleteCmd) Run(ctx context.Context) error {
	return deleteSubmission(ctx, &db.Person{}, c.ID, "person", c.Force)
}

func deleteSubmission(ctx context.Context, model any, id int, kind string, force bool) error {
	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	if err := q.Select(model).Where("id = ?", id).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%s %d not found", kind, id)
		}
		return err
	}

	if !force {
		fmt.Printf("Delete %s %d? [y/N] ", kind, id)
		answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return err
		}
		answer = strings.TrimSpace(strings.ToLower(answer))
		if answer != "y" && answer != "yes" {
			fmt.Println("Aborted.")
			return nil
		}
	}

	if _, err := q.Delete(model).WherePK().Exec(ctx); err != nil {
		return err
	}
	if err := q.Commit(); err != nil {
		return err
	}
	fmt.Printf("Deleted %s %d\n", kind, id)
	return nil
}
