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

type ProjectCmd struct {
	List   ProjectListCmd   `cmd:"" help:"List all projects."`
	Show   ProjectShowCmd   `cmd:"" help:"Show project details."`
	Create ProjectCreateCmd `cmd:"" help:"Create a new project."`
	Update ProjectUpdateCmd `cmd:"" help:"Update a project."`
	Delete ProjectDeleteCmd `cmd:"" help:"Delete a project."`
}

type ProjectListCmd struct{}

func (c *ProjectListCmd) Run(ctx context.Context) error {
	projects, err := pw.NewQueries(ctx).ListProjects()
	if err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "ID\tLINKNAME\tNAME\tLIST EMAIL\n")
	for _, p := range projects {
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\n",
			p.ID, p.Linkname, p.Name, p.Listemail)
	}
	return w.Flush()
}

type ProjectShowCmd struct {
	Linkname string `arg:"" help:"Project linkname."`
}

func (c *ProjectShowCmd) Run(ctx context.Context) error {
	project, err := pw.NewQueries(ctx).GetProjectByLinkname(c.Linkname)
	if err != nil {
		return fmt.Errorf("project %q not found", c.Linkname)
	}

	printField("ID", fmt.Sprintf("%d", project.ID))
	printField("Linkname", project.Linkname)
	printField("Name", project.Name)
	printField("List ID", project.Listid)
	printField("List email", project.Listemail)
	printField("Web URL", project.WebURL)
	printField("SCM URL", project.ScmURL)
	printField("Web SCM URL", project.WebScmURL)
	printField("List archive URL", project.ListArchiveURL)
	printField("List archive URL format", project.ListArchiveURLFormat)
	printField("Subject match", project.SubjectMatch)
	printField("Commit URL format", project.CommitURLFormat)
	printField("Nav HTML", project.NavHTML)
	fmt.Printf("%-20s %t\n", "Send notifications:", project.SendNotifications)
	fmt.Printf("%-20s %t\n", "Use tags:", project.UseTags)
	fmt.Printf("%-20s %t\n", "Show dependencies:", project.ShowDependencies)
	fmt.Printf("%-20s %t\n", "Auto supersede:", project.AutoSupersede)

	return nil
}

type ProjectCreateCmd struct {
	Name                 string `required:"" short:"n" help:"Display name."`
	Linkname             string `required:"" short:"l" help:"URL-safe identifier."`
	ListID               string `required:"" short:"i" help:"Mailing list ID."`
	ListEmail            string `required:"" short:"e" help:"Mailing list email."`
	WebURL               string `name:"web-url" help:"Project website URL."`
	ScmURL               string `name:"scm-url" help:"Source code management URL."`
	WebScmURL            string `name:"webscm-url" help:"Web SCM URL."`
	ListArchiveURL       string `name:"list-archive-url" help:"List archive URL."`
	ListArchiveURLFormat string `name:"list-archive-url-format" help:"List archive URL format string."`
	SubjectMatch         string `name:"subject-match" help:"Subject filter regex."`
	CommitURL            string `name:"commit-url-format" help:"Commit URL format string."`
	NavHTML              string `name:"nav-html" help:"Navigation HTML."`
	SendNotifications    bool   `name:"send-notifications" negatable:"" help:"Send patch state email notifications."`
	UseTags              bool   `name:"use-tags" negatable:"" help:"Display patch tags."`
	ShowDependencies     bool   `name:"show-dependencies" negatable:"" help:"Display series dependencies."`
	AutoSupersede        bool   `name:"auto-supersede" negatable:"" help:"Automatically supersede earlier patches."`
}

func (c *ProjectCreateCmd) Run(ctx context.Context) error {
	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	project := db.Project{
		Name:                 c.Name,
		Linkname:             c.Linkname,
		Listid:               c.ListID,
		Listemail:            c.ListEmail,
		WebURL:               c.WebURL,
		ScmURL:               c.ScmURL,
		WebScmURL:            c.WebScmURL,
		ListArchiveURL:       c.ListArchiveURL,
		ListArchiveURLFormat: c.ListArchiveURLFormat,
		SubjectMatch:         c.SubjectMatch,
		CommitURLFormat:      c.CommitURL,
		NavHTML:              c.NavHTML,
		SendNotifications:    c.SendNotifications,
		UseTags:              c.UseTags,
		ShowDependencies:     c.ShowDependencies,
		AutoSupersede:        c.AutoSupersede,
	}

	err = q.Insert(&project)
	if err != nil {
		return err
	}

	err = q.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Created project %q (id=%d)\n", project.Linkname, project.ID)
	return nil
}

type ProjectUpdateCmd struct {
	Linkname             string  `arg:"" help:"Project linkname."`
	NewLinkname          string  `name:"new-linkname" help:"New project linkname."`
	Name                 string  `short:"n" help:"Display name."`
	ListID               string  `name:"list-id" help:"Mailing list ID."`
	ListEmail            string  `name:"list-email" help:"Mailing list email."`
	WebURL               *string `name:"web-url" help:"Project website URL."`
	ScmURL               *string `name:"scm-url" help:"Source code management URL."`
	WebScmURL            *string `name:"webscm-url" help:"Web SCM URL."`
	ListArchiveURL       *string `name:"list-archive-url" help:"List archive URL."`
	ListArchiveURLFormat *string `name:"list-archive-url-format" help:"List archive URL format string."`
	SubjectMatch         *string `name:"subject-match" help:"Subject filter regex."`
	CommitURL            *string `name:"commit-url-format" help:"Commit URL format string."`
	NavHTML              *string `name:"nav-html" help:"Navigation HTML."`
	SendNotifications    *bool   `name:"send-notifications" negatable:"" help:"Send patch state email notifications."`
	UseTags              *bool   `name:"use-tags" negatable:"" help:"Display patch tags."`
	ShowDependencies     *bool   `name:"show-dependencies" negatable:"" help:"Display series dependencies."`
	AutoSupersede        *bool   `name:"auto-supersede" negatable:"" help:"Automatically supersede earlier patches."`
}

func (c *ProjectUpdateCmd) Run(ctx context.Context) error {
	queries, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer queries.Rollback()

	project, err := queries.GetProjectByLinkname(c.Linkname)
	if err != nil {
		return fmt.Errorf("project %q not found", c.Linkname)
	}

	q := queries.Update(project).WherePK()
	updated := false
	if c.NewLinkname != "" {
		q = q.Set("linkname = ?", c.NewLinkname)
		updated = true
	}
	if c.Name != "" {
		q = q.Set("name = ?", c.Name)
		updated = true
	}
	if c.ListID != "" {
		q = q.Set("listid = ?", c.ListID)
		updated = true
	}
	if c.ListEmail != "" {
		q = q.Set("listemail = ?", c.ListEmail)
		updated = true
	}
	if c.WebURL != nil {
		q = q.Set("web_url = ?", *c.WebURL)
		updated = true
	}
	if c.ScmURL != nil {
		q = q.Set("scm_url = ?", *c.ScmURL)
		updated = true
	}
	if c.WebScmURL != nil {
		q = q.Set("webscm_url = ?", *c.WebScmURL)
		updated = true
	}
	if c.ListArchiveURL != nil {
		q = q.Set("list_archive_url = ?", *c.ListArchiveURL)
		updated = true
	}
	if c.ListArchiveURLFormat != nil {
		q = q.Set("list_archive_url_format = ?", *c.ListArchiveURLFormat)
		updated = true
	}
	if c.SubjectMatch != nil {
		q = q.Set("subject_match = ?", *c.SubjectMatch)
		updated = true
	}
	if c.CommitURL != nil {
		q = q.Set("commit_url_format = ?", *c.CommitURL)
		updated = true
	}
	if c.NavHTML != nil {
		q = q.Set("nav_html = ?", *c.NavHTML)
		updated = true
	}
	if c.SendNotifications != nil {
		q = q.Set("send_notifications = ?", *c.SendNotifications)
		updated = true
	}
	if c.UseTags != nil {
		q = q.Set("use_tags = ?", *c.UseTags)
		updated = true
	}
	if c.ShowDependencies != nil {
		q = q.Set("show_dependencies = ?", *c.ShowDependencies)
		updated = true
	}
	if c.AutoSupersede != nil {
		q = q.Set("auto_supersede = ?", *c.AutoSupersede)
		updated = true
	}

	if !updated {
		return fmt.Errorf("no fields to update")
	}

	_, err = q.Exec(ctx)
	if err != nil {
		return err
	}

	err = queries.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Updated project %q\n", c.Linkname)
	return nil
}

type ProjectDeleteCmd struct {
	Force    bool   `short:"f" help:"Skip confirmation."`
	Linkname string `arg:"" help:"Project linkname."`
}

func (c *ProjectDeleteCmd) Run(ctx context.Context) error {
	q, err := pw.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer q.Rollback()

	project, err := q.GetProjectByLinkname(c.Linkname)
	if err != nil {
		return fmt.Errorf("project %q not found", c.Linkname)
	}

	if !c.Force {
		fmt.Printf("Delete project %q (id=%d)? [y/N] ", project.Linkname, project.ID)
		reader := bufio.NewReader(os.Stdin)
		answer, _ := reader.ReadString('\n')
		answer = strings.TrimSpace(strings.ToLower(answer))
		if answer != "y" && answer != "yes" {
			fmt.Println("Aborted.")
			return nil
		}
	}

	_, err = q.Delete(project).WherePK().Exec(ctx)
	if err != nil {
		return err
	}

	err = q.Commit()
	if err != nil {
		return err
	}

	fmt.Printf("Deleted project %q\n", project.Linkname)
	return nil
}

func printField(label, value string) {
	if value != "" {
		fmt.Printf("%-20s %s\n", label+":", value)
	}
}
