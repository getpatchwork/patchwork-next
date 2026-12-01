// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package web

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/getpatchwork/patchwork/pkg/config"
	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/db/migrations"
)

func TestCoverCommentAddressedPermissions(t *testing.T) {
	for _, role := range []string{"submitter", "author", "unrelated"} {
		t.Run(role, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Database.URL = "sqlite://" + filepath.Join(t.TempDir(), "test.db")
			database, err := db.Open(cfg)
			require.NoError(t, err)
			t.Cleanup(func() { database.Close() })
			ctx := context.Background()
			require.NoError(t, migrations.RunMigrations(ctx, database))
			q := db.New(ctx, database)
			user := db.User{Username: role, Email: role + "@test", DateJoined: time.Now(), IsActive: true}
			require.NoError(t, q.Insert(&user))
			project := db.Project{Linkname: "test", Name: "Test", Listid: "test", Listemail: "test@test"}
			require.NoError(t, q.Insert(&project))
			submitter := db.Person{Email: "submitter@test"}
			if role == "submitter" {
				submitter.UserID = &user.ID
			}
			require.NoError(t, q.Insert(&submitter))
			author := db.Person{Email: "author@test"}
			if role == "author" {
				author.UserID = &user.ID
			}
			require.NoError(t, q.Insert(&author))
			cover := db.Cover{
				Msgid: "<cover@test>", Date: time.Now(), SubmitterID: submitter.ID,
				ProjectID: project.ID, Name: "cover",
			}
			require.NoError(t, q.Insert(&cover))
			comment := db.CoverComment{
				Msgid: "<comment@test>", Date: time.Now(),
				SubmitterID: author.ID, CoverID: cover.ID,
			}
			require.NoError(t, q.Insert(&comment))

			h := &webHandler{cfg: cfg, db: database, csrfKey: []byte("test")}
			router := chi.NewRouter()
			router.Use(db.Middleware(database, nil))
			router.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), webUserKey, &user)))
				})
			})
			router.Post("/project/{linkname}/cover/{msgid}/comment/{commentID}/addressed", h.CoverCommentAddressed)
			path := fmt.Sprintf("/project/test/cover/cover@test/comment/%d/addressed", comment.ID)
			r := httptest.NewRequest(http.MethodPost, path, nil)
			csrfCookie := &http.Cookie{Name: "csrftoken", Value: strings.Repeat("a", 64)}
			r.AddCookie(csrfCookie)
			form := url.Values{"csrftoken": {h.csrfToken(r)}, "addressed": {"true"}}
			r = httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
			r.AddCookie(csrfCookie)
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			var addressed sql.NullBool
			require.NoError(t, database.NewRaw("SELECT addressed FROM cover_comment WHERE id = ?", comment.ID).Scan(ctx, &addressed))
			if role == "unrelated" {
				require.Equal(t, http.StatusForbidden, w.Code)
				require.False(t, addressed.Valid)
			} else {
				require.Equal(t, http.StatusFound, w.Code)
				require.True(t, addressed.Valid)
				require.True(t, addressed.Bool)
			}
		})
	}
}
