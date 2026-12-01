// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package admin

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"text/tabwriter"

	"github.com/getpatchwork/patchwork/cmd/pw/pw"
	"github.com/getpatchwork/patchwork/pkg/db"
)

type TagCmd struct {
	List   TagListCmd   `cmd:"" help:"List tags."`
	Create TagCreateCmd `cmd:"" help:"Create a tag."`
	Update TagUpdateCmd `cmd:"" help:"Update a tag."`
	Delete TagDeleteCmd `cmd:"" help:"Delete a tag."`
}

type TagUpdateCmd struct {
	Name       string  `arg:"" help:"Tag name to update."`
	NewName    *string `name:"new-name" help:"New tag name."`
	Pattern    *string `help:"Regex pattern to match."`
	Abbrev     *string `help:"Short abbreviation."`
	ShowColumn *bool   `name:"show-column" negatable:"" help:"Show in list columns."`
}

func (c *TagUpdateCmd) Run(ctx context.Context) error {
	queries, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer queries.Rollback()
	tag, err := queries.GetTagByName(c.Name)
	if err != nil {
		return fmt.Errorf("tag %q not found", c.Name)
	}
	q := queries.Update(tag).WherePK()
	updated := false
	if c.NewName != nil {
		if *c.NewName == "" {
			return fmt.Errorf("tag name cannot be empty")
		}
		q = q.Set("name = ?", *c.NewName)
		updated = true
	}
	if c.Pattern != nil {
		if _, err := regexp.Compile(*c.Pattern); err != nil {
			return fmt.Errorf("invalid tag pattern: %w", err)
		}
		q = q.Set("pattern = ?", *c.Pattern)
		updated = true
	}
	if c.Abbrev != nil {
		if *c.Abbrev == "" {
			return fmt.Errorf("tag abbreviation cannot be empty")
		}
		q = q.Set("abbrev = ?", *c.Abbrev)
		updated = true
	}
	if c.ShowColumn != nil {
		q = q.Set("show_column = ?", *c.ShowColumn)
		updated = true
	}
	if !updated {
		return fmt.Errorf("no fields to update")
	}
	if _, err := q.Exec(ctx); err != nil {
		return err
	}
	if err := queries.Commit(); err != nil {
		return err
	}
	fmt.Printf("Updated tag %q\n", c.Name)
	return nil
}

type TagListCmd struct{}

func (c *TagListCmd) Run(ctx context.Context) error {
	var tags []db.Tag
	err := pw.NewQueries(ctx).Select(&tags).
		OrderExpr("id ASC").
		Scan(ctx)
	if err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "ID\tNAME\tABBREV\tPATTERN\tSHOW COLUMN\n")
	for _, t := range tags {
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%v\n",
			t.ID, t.Name, t.Abbrev, t.Pattern, t.ShowColumn)
	}
	return w.Flush()
}

type TagCreateCmd struct {
	Name       string `required:"" short:"n" help:"Tag name."`
	Pattern    string `required:"" short:"p" help:"Regex pattern to match."`
	Abbrev     string `required:"" short:"a" help:"Short abbreviation."`
	ShowColumn bool   `name:"show-column" default:"true" help:"Show in list columns."`
}

func (c *TagCreateCmd) Run(ctx context.Context) error {
	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	tag := db.Tag{
		Name:       c.Name,
		Pattern:    c.Pattern,
		Abbrev:     c.Abbrev,
		ShowColumn: c.ShowColumn,
	}
	err = q.Insert(&tag)
	if err != nil {
		return err
	}

	err = q.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Created tag %q (id=%d)\n", tag.Name, tag.ID)
	return nil
}

type TagDeleteCmd struct {
	Force bool   `short:"f" help:"Skip confirmation."`
	Name  string `arg:"" help:"Tag name to delete."`
}

func (c *TagDeleteCmd) Run(ctx context.Context) error {
	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	tag, err := q.GetTagByName(c.Name)
	if err != nil {
		return fmt.Errorf("tag %q not found", c.Name)
	}

	if !c.Force {
		fmt.Printf("Delete tag %q (id=%d)? [y/N] ", tag.Name, tag.ID)
		reader := bufio.NewReader(os.Stdin)
		answer, _ := reader.ReadString('\n')
		answer = strings.TrimSpace(strings.ToLower(answer))
		if answer != "y" && answer != "yes" {
			fmt.Println("Aborted.")
			return nil
		}
	}

	_, err = q.Delete(tag).WherePK().Exec(ctx)
	if err != nil {
		return err
	}

	err = q.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Deleted tag %q\n", c.Name)
	return nil
}
