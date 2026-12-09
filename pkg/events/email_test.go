// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package events

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/emersion/go-message/mail"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/getpatchwork/patchwork/pkg/config"
)

func TestSendEmailMaildir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "outbox")
	cfg := config.SMTPConfig{From: "pw@example.com", Directory: dir}

	for range 2 {
		err := SendEmail(&cfg, "dev@example.com", "hello", "body\n",
			map[string]string{"Precedence": "bulk"})
		require.NoError(t, err)
	}

	tmp, err := os.ReadDir(filepath.Join(dir, "tmp"))
	require.NoError(t, err)
	assert.Empty(t, tmp)

	msgs, err := os.ReadDir(filepath.Join(dir, "new"))
	require.NoError(t, err)
	require.Len(t, msgs, 2)

	info, err := msgs[0].Info()
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	f, err := os.Open(filepath.Join(dir, "new", msgs[0].Name()))
	require.NoError(t, err)
	defer f.Close()
	r, err := mail.CreateReader(f)
	require.NoError(t, err)

	subject, err := r.Header.Subject()
	require.NoError(t, err)
	assert.Equal(t, "hello", subject)
	assert.Equal(t, "dev@example.com", r.Header.Get("Delivered-To"))
	assert.Equal(t, "bulk", r.Header.Get("Precedence"))

	p, err := r.NextPart()
	require.NoError(t, err)
	body, err := io.ReadAll(p.Body)
	require.NoError(t, err)
	assert.Equal(t, "body\n", string(body))
}
