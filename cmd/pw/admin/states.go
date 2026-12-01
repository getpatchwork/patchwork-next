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
	"strings"
	"text/tabwriter"

	"github.com/getpatchwork/patchwork/cmd/pw/pw"
	"github.com/getpatchwork/patchwork/pkg/db"
)

type StateCmd struct {
	List   StateListCmd   `cmd:"" help:"List states."`
	Create StateCreateCmd `cmd:"" help:"Create a state."`
	Update StateUpdateCmd `cmd:"" help:"Update a state."`
	Delete StateDeleteCmd `cmd:"" help:"Delete a state."`
}

type StateUpdateCmd struct {
	Slug           string  `arg:"" help:"State slug to update."`
	Name           *string `help:"State name."`
	NewSlug        *string `name:"new-slug" help:"New URL-safe slug."`
	Ordering       *int    `help:"Sort order."`
	ActionRequired *bool   `name:"action-required" negatable:"" help:"Whether this state requires action."`
}

func (c *StateUpdateCmd) Run(ctx context.Context) error {
	queries, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer queries.Rollback()
	state, err := queries.GetStateBySlug(c.Slug)
	if err != nil {
		return fmt.Errorf("state %q not found", c.Slug)
	}
	q := queries.Update(state).WherePK()
	updated := false
	if c.Name != nil {
		if *c.Name == "" {
			return fmt.Errorf("state name cannot be empty")
		}
		q = q.Set("name = ?", *c.Name)
		updated = true
	}
	if c.NewSlug != nil {
		if *c.NewSlug == "" {
			return fmt.Errorf("state slug cannot be empty")
		}
		q = q.Set("slug = ?", *c.NewSlug)
		updated = true
	}
	if c.Ordering != nil {
		q = q.Set("ordering = ?", *c.Ordering)
		updated = true
	}
	if c.ActionRequired != nil {
		q = q.Set("action_required = ?", *c.ActionRequired)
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
	fmt.Printf("Updated state %q\n", c.Slug)
	return nil
}

type StateListCmd struct{}

func (c *StateListCmd) Run(ctx context.Context) error {
	states, err := pw.NewQueries(ctx).ListStates()
	if err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "ID\tNAME\tSLUG\tORDERING\tACTION REQUIRED\n")
	for _, s := range states {
		fmt.Fprintf(w, "%d\t%s\t%s\t%d\t%v\n",
			s.ID, s.Name, s.Slug, s.Ordering, s.ActionRequired)
	}
	return w.Flush()
}

type StateCreateCmd struct {
	Name           string `required:"" short:"n" help:"State name."`
	Slug           string `required:"" short:"s" help:"URL-safe slug."`
	Ordering       int    `required:"" short:"o" help:"Sort order."`
	ActionRequired bool   `name:"action-required" help:"Whether this state requires action."`
}

func (c *StateCreateCmd) Run(ctx context.Context) error {
	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	state := db.State{
		Name:           c.Name,
		Slug:           c.Slug,
		Ordering:       c.Ordering,
		ActionRequired: c.ActionRequired,
	}
	err = q.Insert(&state)
	if err != nil {
		return err
	}

	err = q.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Created state %q (id=%d)\n", state.Name, state.ID)
	return nil
}

type StateDeleteCmd struct {
	Force bool   `short:"f" help:"Skip confirmation."`
	Slug  string `arg:"" help:"State slug to delete."`
}

func (c *StateDeleteCmd) Run(ctx context.Context) error {
	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	state, err := q.GetStateBySlug(c.Slug)
	if err != nil {
		return fmt.Errorf("state %q not found", c.Slug)
	}

	if !c.Force {
		fmt.Printf("Delete state %q (id=%d)? [y/N] ", state.Name, state.ID)
		reader := bufio.NewReader(os.Stdin)
		answer, _ := reader.ReadString('\n')
		answer = strings.TrimSpace(strings.ToLower(answer))
		if answer != "y" && answer != "yes" {
			fmt.Println("Aborted.")
			return nil
		}
	}

	_, err = q.Delete(state).WherePK().Exec(ctx)
	if err != nil {
		return err
	}

	err = q.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Deleted state %q\n", state.Name)
	return nil
}
