// Patchwork - automated patch tracking system
// Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
//
// SPDX-License-Identifier: GPL-2.0-or-later

package web

//go:generate go tool templ generate

import (
	"context"
	"crypto/rand"
	"embed"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/uptrace/bun"

	"github.com/getpatchwork/patchwork/pkg/config"
	"github.com/getpatchwork/patchwork/pkg/db"
	"github.com/getpatchwork/patchwork/pkg/log"
)

func urlParam(r *http.Request, key string) string {
	v, _ := url.PathUnescape(chi.URLParam(r, key))
	return v
}

//go:embed static/*
var staticFS embed.FS

func NewRouter(cfg *config.Config, database *bun.DB, bus db.EventBus, version string) chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.StripSlashes)
	if t := cfg.Http.SlowRequest.Duration(); t > 0 {
		r.Use(slowRequestLogger(t))
	}
	if t := cfg.Http.SlowQuery.Duration(); t > 0 {
		database = database.WithQueryHook(db.NewSlowQueryHook(t))
	}
	r.Use(db.Middleware(database, bus))

	csrfKey := ensureCsrfKey(database)
	h := &webHandler{cfg: cfg, db: database, csrfKey: csrfKey, version: version}
	h.customCSS = readOptionalFile(cfg.Http.CustomCSS)
	h.navHTML = readOptionalFile(cfg.Http.NavHTML)
	h.footerHTML = readOptionalFile(cfg.Http.FooterHTML)
	r.Use(h.sessionMiddleware)

	sub, _ := fs.Sub(staticFS, "static")
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(sub))))
	if h.customCSS != "" {
		r.Get("/static/custom.css", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			_, _ = w.Write([]byte(h.customCSS))
		})
	}

	r.Get("/", h.ProjectList)
	r.Get("/project/{linkname}", h.ProjectDetail)
	r.Get("/project/{linkname}/list", h.PatchList)
	r.Get("/project/{linkname}/bundles", h.ProjectBundleList)
	r.Post("/project/{linkname}/list", h.PatchListAction)
	r.Get("/project/{linkname}/patch/{msgid}", h.PatchDetailPage)
	r.Post("/project/{linkname}/patch/{msgid}", h.PatchUpdate)
	r.Post("/project/{linkname}/patch/{msgid}/comment/{commentID}/addressed", h.CommentAddressed)
	r.Get("/project/{linkname}/patch/{msgid}/mbox", h.PatchMboxPage)
	r.Get("/project/{linkname}/patch/{msgid}/raw", h.PatchRawPage)
	r.Get("/project/{linkname}/cover/{msgid}", h.CoverDetailPage)
	r.Post("/project/{linkname}/cover/{msgid}/comment/{commentID}/addressed", h.CoverCommentAddressed)
	r.Get("/project/{linkname}/cover/{msgid}/mbox", h.CoverMboxPage)

	r.Get("/patch/{id}", h.PatchRedirect)
	r.Get("/patch/{id}/mbox", h.PatchMboxByID)
	r.Get("/patch/{id}/raw", h.PatchRawByID)
	r.Get("/cover/{id}", h.CoverRedirect)
	r.Get("/cover/{id}/mbox", h.CoverMboxByID)

	r.Get("/series/{id}/mbox", h.SeriesMbox)
	r.Get("/bundle/{username}/{bundlename}/mbox", h.BundleMbox)

	r.Get("/comment/{id}", h.CommentRedirect)

	r.Get("/user/login", h.LoginPage)
	r.Post("/user/login", h.LoginSubmit)
	r.Post("/user/logout", h.LogoutSubmit)

	r.Get("/register", h.RegisterPage)
	r.Post("/register", h.RegisterSubmit)
	r.Get("/confirm/{key}", h.ConfirmHandler)

	r.Get("/user", h.ProfilePage)
	r.Post("/user", h.ProfileUpdate)
	r.Get("/user/link", h.LinkEmail)
	r.Post("/user/link", h.LinkEmail)
	r.Post("/user/unlink/{id}", h.UnlinkEmail)
	r.Get("/user/password-change", h.ChangePassword)
	r.Post("/user/password-change", h.ChangePassword)
	r.Post("/user/generate-token", h.GenerateToken)
	r.Get("/user/password-reset", h.PasswordReset)
	r.Post("/user/password-reset", h.PasswordReset)
	r.Get("/password-reset/{key}", h.PasswordResetConfirm)
	r.Post("/password-reset/{key}", h.PasswordResetConfirm)

	r.Get("/user/todo", h.TodoLists)
	r.Get("/user/todo/{linkname}", h.todoList)
	r.Get("/user/bundles", h.BundleList)
	r.Get("/bundle/{username}/{bundlename}", h.BundleDetail)
	r.Post("/bundle/{username}/{bundlename}", h.BundleUpdate)

	r.Get("/about", func(w http.ResponseWriter, r *http.Request) {
		aboutPage(h.pageCtx(r)).Render(r.Context(), w)
	})

	return r
}

func ensureCsrfKey(database *bun.DB) []byte {
	csrfKey := make([]byte, 32)
	if _, err := rand.Read(csrfKey); err != nil {
		panic("generate CSRF key: " + err.Error())
	}
	ctx := context.Background()
	if _, err := database.NewInsert().Model(&db.CSRFSecret{ID: 1, Key: csrfKey}).
		On("CONFLICT (id) DO NOTHING").Exec(ctx); err != nil {
		panic("store CSRF key: " + err.Error())
	}
	if err := database.NewSelect().Model((*db.CSRFSecret)(nil)).
		Column("key").Where("id = 1").Scan(ctx, &csrfKey); err != nil {
		panic("load CSRF key: " + err.Error())
	}
	if len(csrfKey) != 32 {
		panic("invalid CSRF key length")
	}
	return csrfKey
}

type webHandler struct {
	cfg        *config.Config
	db         *bun.DB
	csrfKey    []byte
	version    string
	customCSS  string
	navHTML    string
	footerHTML string
}

func intStr(n int) string {
	return strconv.Itoa(n)
}

func personName(p *db.Person) string {
	if p == nil {
		return ""
	}
	if p.Name != nil && *p.Name != "" {
		return *p.Name
	}
	return p.Email
}

func patchURL(linkname, msgid string) string {
	clean := strings.TrimPrefix(msgid, "<")
	clean = strings.TrimSuffix(clean, ">")
	return fmt.Sprintf("/project/%s/patch/%s", linkname, url.PathEscape(clean))
}

func coverURL(linkname, msgid string) string {
	clean := strings.TrimPrefix(msgid, "<")
	clean = strings.TrimSuffix(clean, ">")
	return fmt.Sprintf("/project/%s/cover/%s", linkname, url.PathEscape(clean))
}

func sortURL(d patchListData, newSort string) string {
	// TODO replace with Clone in go 1.27
	bq, _ := url.ParseQuery(d.BaseQuery.Encode())
	bq.Set("order", newSort)
	return fmt.Sprintf("/project/%s/list?%s", d.Project.Linkname, bq.Encode())
}

func pageURL(baseQuery url.Values, page int) string {
	// TODO replace with Clone in go 1.27
	bq, _ := url.ParseQuery(baseQuery.Encode())
	bq.Set("page", strconv.Itoa(page))
	return "?" + bq.Encode()
}

func highlightDiff(diff string) string {
	var b strings.Builder
	for _, line := range strings.Split(diff, "\n") {
		escaped := html.EscapeString(line)
		switch {
		case strings.HasPrefix(line, "+++ ") || strings.HasPrefix(line, "--- "):
			b.WriteString("<b>")
			b.WriteString(escaped)
			b.WriteString("</b>\n")
		case strings.HasPrefix(line, "+"):
			b.WriteString("<ins>")
			b.WriteString(escaped)
			b.WriteString("</ins>\n")
		case strings.HasPrefix(line, "-"):
			b.WriteString("<del>")
			b.WriteString(escaped)
			b.WriteString("</del>\n")
		case strings.HasPrefix(line, "@@"):
			b.WriteString("<mark>")
			b.WriteString(escaped)
			b.WriteString("</mark>\n")
		case strings.HasPrefix(line, "diff "):
			b.WriteString("<b>")
			b.WriteString(escaped)
			b.WriteString("</b>\n")
		default:
			b.WriteString(escaped)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}

var diffstatRe = regexp.MustCompile(`^(\s\S+\s+\|\s+\d+\s)([+-]+)$`)

func highlightMessage(text string) string {
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		escaped := html.EscapeString(line)
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "signed-off-by:"):
			b.WriteString("<sob>")
			b.WriteString(escaped)
			b.WriteString("</sob>\n")
		case strings.HasPrefix(lower, "acked-by:"),
			strings.HasPrefix(lower, "reviewed-by:"),
			strings.HasPrefix(lower, "tested-by:"),
			strings.HasPrefix(lower, "reported-by:"),
			strings.HasPrefix(lower, "nacked-by:"):
			b.WriteString("<trailer>")
			b.WriteString(escaped)
			b.WriteString("</trailer>\n")
		case strings.HasPrefix(line, "> ") || line == ">":
			b.WriteString("<q>")
			b.WriteString(escaped)
			b.WriteString("</q>\n")
		case diffstatRe.MatchString(line):
			m := diffstatRe.FindStringSubmatch(line)
			prefix := html.EscapeString(m[1])
			bar := m[2]
			b.WriteString(html.EscapeString(prefix))
			for _, c := range bar {
				if c == '+' {
					b.WriteString(`<ins>+</ins>`)
				} else {
					b.WriteString(`<del>-</del>`)
				}
			}
			b.WriteByte('\n')
		default:
			b.WriteString(escaped)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func commitMessage(p db.Patch) string {
	msg := p.Name
	if p.Content != nil && *p.Content != "" {
		msg += "\n\n" + *p.Content
	}
	return msg
}

func coverMessage(c db.Cover) string {
	msg := c.Name
	if c.Content != nil && *c.Content != "" {
		msg += "\n\n" + *c.Content
	}
	return msg
}

func isURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func slowRequestLogger(threshold time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			next.ServeHTTP(w, r)
			dur := time.Since(start)
			if dur >= threshold {
				log.Warnf("slow request (%s): %s %s",
					dur.Round(time.Millisecond), r.Method, r.URL.Path)
			}
		})
	}
}

func readOptionalFile(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("read %s: %s", path, err)
	}
	return strings.TrimSpace(string(data))
}

func (h *webHandler) pageCtx(r *http.Request) pageContext {
	return pageContext{
		User:       getWebUser(r),
		CSRFToken:  h.csrfToken(r),
		Version:    h.version,
		CustomCSS:  h.customCSS != "",
		NavHTML:    h.navHTML,
		FooterHTML: h.footerHTML,
	}
}

func (h *webHandler) projectPageCtx(r *http.Request, p *db.Project) pageContext {
	pc := h.pageCtx(r)
	pc.ProjectNavHTML = p.NavHTML
	return pc
}

func notFoundPage(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte("Not found"))
}

func forbiddenPage(w http.ResponseWriter) {
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte("Forbidden"))
}

func serverErrorPage(w http.ResponseWriter, msg string, err error) {
	log.ErrLogger().Output(3, fmt.Sprintf("%s: %v", msg, err))
	http.Error(w, "Internal Server Error", http.StatusInternalServerError)
}
