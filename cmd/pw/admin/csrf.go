// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package admin

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/getpatchwork/patchwork/cmd/pw/pw"
	"github.com/getpatchwork/patchwork/pkg/db"
)

type CSRFCmd struct {
	Regenerate CSRFRegenerateCmd `cmd:"" help:"Regenerate the CSRF signing key."`
}

type CSRFRegenerateCmd struct {
	Force bool `short:"f" help:"Skip confirmation."`
}

func (c *CSRFRegenerateCmd) Run(ctx context.Context) error {
	if !c.Force {
		answer, err := readLine("Regenerate the CSRF signing key and invalidate open forms? [y/N] ")
		if err != nil {
			return err
		}
		answer = strings.ToLower(answer)
		if answer != "y" && answer != "yes" {
			fmt.Println("Aborted.")
			return nil
		}
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return fmt.Errorf("generate CSRF key: %w", err)
	}
	_, err := pw.GetDB(ctx).NewInsert().Model(&db.CSRFSecret{ID: 1, Key: key}).
		On("CONFLICT (id) DO UPDATE").Set("key = EXCLUDED.key").Exec(ctx)
	if err != nil {
		return fmt.Errorf("store CSRF key: %w", err)
	}
	fmt.Println("CSRF signing key regenerated. Restart all pw http instances to apply it.")
	return nil
}
