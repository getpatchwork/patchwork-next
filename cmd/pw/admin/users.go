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
	"time"

	"golang.org/x/term"

	"github.com/getpatchwork/patchwork/cmd/pw/pw"
	"github.com/getpatchwork/patchwork/pkg/db"
)

type UserCmd struct {
	List   UserListCmd   `cmd:"" help:"List users."`
	Create UserCreateCmd `cmd:"" help:"Create a user."`
	Update UserUpdateCmd `cmd:"" help:"Update a user."`
	Delete UserDeleteCmd `cmd:"" help:"Delete a user."`
	Passwd UserPasswdCmd `cmd:"" help:"Change a user password."`
}

type UserUpdateCmd struct {
	Username     string  `arg:"" help:"Username to update."`
	NewUsername  string  `name:"new-username" help:"New username."`
	Email        *string `help:"Email address."`
	FirstName    *string `name:"first-name" help:"First name."`
	LastName     *string `name:"last-name" help:"Last name."`
	Admin        *bool   `negatable:"" help:"Grant admin privileges."`
	Active       *bool   `negatable:"" help:"Allow login."`
	SendEmail    *bool   `name:"send-email" negatable:"" help:"Send notification emails."`
	ItemsPerPage *int    `name:"items-per-page" help:"Items per page."`
	ShowIds      *bool   `name:"show-ids" negatable:"" help:"Show IDs in lists."`
}

func (c *UserUpdateCmd) Run(ctx context.Context) error {
	queries, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer queries.Rollback()
	user, err := getUserByUsername(queries, c.Username)
	if err != nil {
		return fmt.Errorf("user %q not found", c.Username)
	}
	q := queries.Update(user).WherePK()
	updated := false
	if c.NewUsername != "" {
		q = q.Set("username = ?", c.NewUsername)
		updated = true
	}
	if c.Email != nil {
		q = q.Set("email = ?", *c.Email)
		updated = true
	}
	if c.FirstName != nil {
		q = q.Set("first_name = ?", *c.FirstName)
		updated = true
	}
	if c.LastName != nil {
		q = q.Set("last_name = ?", *c.LastName)
		updated = true
	}
	if c.Admin != nil {
		q = q.Set("is_admin = ?", *c.Admin)
		updated = true
	}
	if c.Active != nil {
		q = q.Set("is_active = ?", *c.Active)
		updated = true
	}
	if c.SendEmail != nil {
		q = q.Set("send_email = ?", *c.SendEmail)
		updated = true
	}
	if c.ItemsPerPage != nil {
		if *c.ItemsPerPage < 1 {
			return fmt.Errorf("items per page must be positive")
		}
		q = q.Set("items_per_page = ?", *c.ItemsPerPage)
		updated = true
	}
	if c.ShowIds != nil {
		q = q.Set("show_ids = ?", *c.ShowIds)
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
	fmt.Printf("Updated user %q\n", c.Username)
	return nil
}

type UserListCmd struct{}

func (c *UserListCmd) Run(ctx context.Context) error {
	var users []db.User
	err := pw.NewQueries(ctx).Select(&users).
		OrderExpr("username ASC").
		Scan(ctx)
	if err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "ID\tUSERNAME\tEMAIL\tACTIVE\tADMIN\n")
	for _, u := range users {
		fmt.Fprintf(w, "%d\t%s\t%s\t%v\t%v\n",
			u.ID, u.Username, u.Email,
			u.IsActive, u.IsAdmin)
	}
	return w.Flush()
}

type UserCreateCmd struct {
	Username string `short:"u" help:"Username."`
	Email    string `short:"e" help:"Email address."`
	Admin    bool   `help:"Grant admin privileges."`
}

func (c *UserCreateCmd) Run(ctx context.Context) error {
	if c.Username == "" {
		var err error
		c.Username, err = readLine("Username: ")
		if err != nil {
			return err
		}
		if c.Username == "" {
			return fmt.Errorf("username cannot be empty")
		}
	}
	if c.Email == "" {
		var err error
		c.Email, err = readLine("Email: ")
		if err != nil {
			return err
		}
	}

	password, err := readPassword("Password: ")
	if err != nil {
		return err
	}
	if password == "" {
		return fmt.Errorf("password cannot be empty")
	}
	confirm, err := readPassword("Confirm password: ")
	if err != nil {
		return err
	}
	if password != confirm {
		return fmt.Errorf("passwords do not match")
	}

	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	user := db.User{
		Username:   c.Username,
		Email:      c.Email,
		Password:   db.HashPassword(password),
		IsAdmin:    c.Admin,
		IsActive:   true,
		DateJoined: time.Now(),
	}
	err = q.Insert(&user)
	if err != nil {
		if db.IsUniqueViolation(err) {
			return fmt.Errorf("a user with that username already exists")
		}
		return err
	}

	err = q.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Created user %q (id=%d)\n", user.Username, user.ID)
	return nil
}

type UserDeleteCmd struct {
	Force    bool   `short:"f" help:"Skip confirmation."`
	Username string `arg:"" help:"Username to delete."`
}

func (c *UserDeleteCmd) Run(ctx context.Context) error {
	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	user, err := getUserByUsername(q, c.Username)
	if err != nil {
		return fmt.Errorf("user %q not found", c.Username)
	}

	if !c.Force {
		fmt.Printf("Delete user %q (id=%d)? [y/N] ", user.Username, user.ID)
		reader := bufio.NewReader(os.Stdin)
		answer, _ := reader.ReadString('\n')
		answer = strings.TrimSpace(strings.ToLower(answer))
		if answer != "y" && answer != "yes" {
			fmt.Println("Aborted.")
			return nil
		}
	}

	_, err = q.Delete(user).WherePK().Exec(ctx)
	if err != nil {
		return err
	}

	err = q.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Deleted user %q\n", c.Username)
	return nil
}

type UserPasswdCmd struct {
	Username string `arg:"" help:"Username to change password for."`
}

func (c *UserPasswdCmd) Run(ctx context.Context) error {
	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	user, err := getUserByUsername(q, c.Username)
	if err != nil {
		return fmt.Errorf("user %q not found", c.Username)
	}

	password, err := readPassword("New password: ")
	if err != nil {
		return err
	}
	confirm, err := readPassword("Confirm password: ")
	if err != nil {
		return err
	}
	if password != confirm {
		return fmt.Errorf("passwords do not match")
	}
	if password == "" {
		return fmt.Errorf("password cannot be empty")
	}

	_, err = q.Update(user).
		WherePK().
		Set("password = ?", db.HashPassword(password)).
		Exec(ctx)
	if err != nil {
		return err
	}

	err = q.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Password updated for %q\n", c.Username)
	return nil
}

func readLine(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	return strings.TrimSpace(line), err
}

func getUserByUsername(q *db.Queries, username string) (*db.User, error) {
	var user db.User
	err := q.Select(&user).Where("username = ?", username).Scan(q.Ctx)
	return &user, err
}

// stdinReader is shared across readPassword calls so that a single reader's
// buffered read-ahead is not discarded between the password and confirmation
// prompts. A fresh bufio.Reader per call would swallow the second line.
var stdinReader = bufio.NewReader(os.Stdin)

func readPassword(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	if term.IsTerminal(int(os.Stdin.Fd())) {
		pw, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		return string(pw), err
	}
	line, err := stdinReader.ReadString('\n')
	return strings.TrimSpace(line), err
}
