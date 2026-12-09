#!/usr/bin/env bash
# Patchwork - automated patch tracking system
# Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
#
# SPDX-License-Identifier: GPL-2.0-or-later

# Exercise every "pw admin" subcommand plus "pw config" and "pw db" against a
# throwaway SQLite database.

. "$(dirname "$0")/_init.sh"

last_id() { sed -n 's/.*id=\([0-9]*\).*/\1/p' <<<"$1" | tail -1; }

db_init

section "config"
info "config print"
pw config print >"$WORKDIR/config.out"
assert_contains "$(cat "$WORKDIR/config.out")" "[database]" "config print output"
info "config url"
out=$(printf 'sqlite\nsmoke.db\n' | pw config url 2>/dev/null)
assert_contains "$out" 'sqlite://smoke.db' "config url output"

section "db"
info "db sync is idempotent"
pw db sync
info "db export refuses a non-Django database"
if pw db export >"$WORKDIR/export.out" 2>&1; then
	fail "pw db export unexpectedly succeeded on a native database"
fi
assert_contains "$(cat "$WORKDIR/export.out")" "Django" "db export error"

section "csrf"
pw admin csrf regenerate -f
first_key=$(sqlite3 -init /dev/null "$DB" 'SELECT hex(key) FROM csrf_secret WHERE id = 1;')
assert_eq 64 "${#first_key}" "CSRF key length"
out=$(printf 'n\n' | pw admin csrf regenerate)
assert_contains "$out" "Aborted." "CSRF rotation cancellation"
assert_eq "$first_key" "$(sqlite3 -init /dev/null "$DB" 'SELECT hex(key) FROM csrf_secret WHERE id = 1;')" "CSRF key unchanged"
printf 'Y\n' | pw admin csrf regenerate
second_key=$(sqlite3 -init /dev/null "$DB" 'SELECT hex(key) FROM csrf_secret WHERE id = 1;')
if [ "$first_key" = "$second_key" ]; then
	fail "CSRF key was not regenerated"
fi
assert_eq 1 "$(db_count csrf_secret)" "CSRF key rows"
pw admin csrf regenerate -f

section "projects"
pw admin project create -n "Smoke" -l smoke -i "$LISTID" -e list@example.com --subject-match '\[PATCH'
pw admin project create -n "Other" -l other -i other.lists.example.com -e other@example.com
out=$(pw admin project list)
assert_contains "$out" "smoke" "project list"
assert_contains "$out" "other" "project list"
pw admin project show smoke >/dev/null
pw admin project update smoke --web-url https://smoke.example.com
pw admin project update smoke --send-notifications --use-tags --show-dependencies \
	--auto-supersede --list-archive-url-format 'https://archive.example/%s' --nav-html '<b>Smoke</b>'
assert_eq '1|1|1|1|https://archive.example/%s|<b>Smoke</b>' \
	"$(sqlite3 -init /dev/null "$DB" 'SELECT send_notifications, use_tags, show_dependencies, auto_supersede, list_archive_url_format, nav_html FROM project WHERE linkname = '\''smoke'\'';')" \
	"project update flags"
pw admin project update smoke --no-send-notifications --no-use-tags \
	--no-show-dependencies --no-auto-supersede --web-url ''
assert_eq '0|0|0|0|' \
	"$(sqlite3 -init /dev/null "$DB" 'SELECT send_notifications, use_tags, show_dependencies, auto_supersede, web_url FROM project WHERE linkname = '\''smoke'\'';')" \
	"project update resets flags"
pw admin project update other --new-linkname renamed
assert_eq 1 "$(sqlite3 -init /dev/null "$DB" "SELECT count(*) FROM project WHERE linkname = 'renamed';")" "project rename"
pw admin project update renamed --new-linkname other
pw admin project create -n "Throwaway" -l throwaway -i tw.lists.example.com -e tw@example.com \
	--send-notifications --use-tags --show-dependencies --auto-supersede \
	--list-archive-url-format 'https://archive.example/%s' --nav-html '<b>Throwaway</b>'
assert_eq '1|1|1|1|https://archive.example/%s|<b>Throwaway</b>' \
	"$(sqlite3 -init /dev/null "$DB" 'SELECT send_notifications, use_tags, show_dependencies, auto_supersede, list_archive_url_format, nav_html FROM project WHERE linkname = '\''throwaway'\'';')" \
	"project create flags"
pw admin project delete -f throwaway

section "users"
pw admin user create -u admin -e admin@example.com --admin < <(set_password)
pw admin user create -u maint -e maint@example.com < <(set_password)
pw admin user create -u dev -e dev@example.com < <(set_password)
out=$(pw admin user list)
assert_contains "$out" "admin" "user list"
assert_contains "$out" "maint" "user list"
pw admin user passwd dev < <(set_password)
pw admin user update dev --new-username developer --email developer@example.com \
	--first-name Developer --last-name Test --admin --no-active --send-email \
	--items-per-page 25 --show-ids
assert_eq 'developer@example.com|Developer|Test|1|0|1|25|1' \
	"$(sqlite3 -init /dev/null "$DB" "SELECT email, first_name, last_name, is_admin, is_active, send_email, items_per_page, show_ids FROM auth_user WHERE username = 'developer';")" \
	"user update fields"
pw admin user update developer --new-username dev --no-admin --active --no-send-email --no-show-ids
assert_eq '0|1|0|0' \
	"$(sqlite3 -init /dev/null "$DB" "SELECT is_admin, is_active, send_email, show_ids FROM auth_user WHERE username = 'dev';")" \
	"user update resets flags"
pw admin user create -u throwaway -e throwaway@example.com < <(set_password)
pw admin user delete -f throwaway

section "tags"
pw admin tag create -n "Smoke-by" -p '^Smoke-by:' -a SM
assert_contains "$(pw admin tag list)" "Smoke-by" "tag list"
pw admin tag update Smoke-by --new-name Review-by --pattern '^Review-by:' \
	--abbrev RV --no-show-column
assert_eq 'Review-by|^Review-by:|RV|0' \
	"$(sqlite3 -init /dev/null "$DB" "SELECT name, pattern, abbrev, show_column FROM tag WHERE name = 'Review-by';")" \
	"tag update fields"
if pw admin tag update Review-by --pattern '[' >"$WORKDIR/tag-update.out" 2>&1; then
	fail "invalid tag pattern unexpectedly accepted"
fi
pw admin tag update Review-by --new-name Smoke-by --show-column
pw admin tag delete -f "Smoke-by"

section "states"
pw admin state create -n "Needs ACK" -s needs-ack -o 42 --action-required
assert_contains "$(pw admin state list)" "needs-ack" "state list"
pw admin state update needs-ack --name "Needs Review" --new-slug needs-review \
	--ordering 43 --no-action-required
assert_eq 'Needs Review|43|0' \
	"$(sqlite3 -init /dev/null "$DB" "SELECT name, ordering, action_required FROM state WHERE slug = 'needs-review';")" \
	"state update fields"
pw admin state update needs-review --new-slug needs-ack --action-required
pw admin state delete -f needs-ack

section "maintainers"
pw admin maintainer add smoke maint
assert_contains "$(pw admin maintainer list smoke)" "maint" "maintainer list"
pw admin maintainer add smoke dev
pw admin maintainer remove smoke dev

section "delegate rules"
out=$(pw admin delegate-rule create --project smoke --user maint --path 'drivers/*' --priority 5)
rule_id=$(last_id "$out")
assert_contains "$(pw admin delegate-rule list smoke)" "drivers/*" "delegate-rule list"
pw admin delegate-rule update "$rule_id" --project other --user dev --path 'net/*' --priority 0
assert_eq 'net/*|0' \
	"$(sqlite3 -init /dev/null "$DB" "SELECT path, priority FROM delegation_rule WHERE id = $rule_id AND project_id = (SELECT id FROM project WHERE linkname = 'other') AND user_id = (SELECT id FROM auth_user WHERE username = 'dev');")" \
	"delegate rule update fields"
pw admin delegate-rule delete -f "$rule_id"

section "webhooks"
out=$(pw admin webhook create --project smoke --user admin \
	--url "http://$SINK_ADDR/hook" --secret "$SECRET" --events '*')
hook_id=$(last_id "$out")
assert_contains "$(pw admin webhook list smoke)" "$SINK_ADDR" "webhook list"
pw admin webhook update "$hook_id" --events patch-created,check-created
out=$(pw admin webhook create --project smoke --user admin --url "http://$SINK_ADDR/tw" --no-active)
tw_id=$(last_id "$out")
pw admin webhook delete -f "$tw_id"

section "gc"
pw admin gc

section "submission deletion"
sqlite3 -init /dev/null "$DB" <<'SQL'
.bail on
INSERT INTO person (email, name) VALUES ('cleanup@example.com', 'Cleanup');
INSERT INTO cover (msgid, date, headers, submitter_id, project_id, name)
VALUES ('<cleanup-cover@test>', datetime('now'), '', (SELECT id FROM person WHERE email = 'cleanup@example.com'),
        (SELECT id FROM project WHERE linkname = 'smoke'), 'Cleanup cover');
INSERT INTO series (project_id, cover_letter_id, date, submitter_id, version, total)
VALUES ((SELECT id FROM project WHERE linkname = 'smoke'),
        (SELECT id FROM cover WHERE msgid = '<cleanup-cover@test>'), datetime('now'),
        (SELECT id FROM person WHERE email = 'cleanup@example.com'), 1, 1);
INSERT INTO patch (msgid, date, headers, submitter_id, project_id, name, series_id, archived)
VALUES ('<cleanup-patch@test>', datetime('now'), '',
        (SELECT id FROM person WHERE email = 'cleanup@example.com'),
        (SELECT id FROM project WHERE linkname = 'smoke'), 'Cleanup patch',
        (SELECT max(id) FROM series), false);
INSERT INTO patch_comment (msgid, date, headers, submitter_id, patch_id)
VALUES ('<cleanup-pc@test>', datetime('now'), '',
        (SELECT id FROM person WHERE email = 'cleanup@example.com'),
        (SELECT id FROM patch WHERE msgid = '<cleanup-patch@test>'));
INSERT INTO patch_comment (msgid, date, headers, submitter_id, patch_id)
VALUES ('<cleanup-cascade@test>', datetime('now'), '',
        (SELECT id FROM person WHERE email = 'cleanup@example.com'),
        (SELECT id FROM patch WHERE msgid = '<cleanup-patch@test>'));
INSERT INTO cover_comment (msgid, date, headers, submitter_id, cover_id)
VALUES ('<cleanup-cc@test>', datetime('now'), '',
        (SELECT id FROM person WHERE email = 'cleanup@example.com'),
        (SELECT id FROM cover WHERE msgid = '<cleanup-cover@test>'));
SQL
person_id=$(sqlite3 -init /dev/null "$DB" "SELECT id FROM person WHERE email = 'cleanup@example.com';")
cover_id=$(sqlite3 -init /dev/null "$DB" "SELECT id FROM cover WHERE msgid = '<cleanup-cover@test>';")
series_id=$(sqlite3 -init /dev/null "$DB" "SELECT max(id) FROM series;")
patch_id=$(sqlite3 -init /dev/null "$DB" "SELECT id FROM patch WHERE msgid = '<cleanup-patch@test>';")
pc_id=$(sqlite3 -init /dev/null "$DB" "SELECT id FROM patch_comment WHERE msgid = '<cleanup-pc@test>';")
cc_id=$(sqlite3 -init /dev/null "$DB" "SELECT id FROM cover_comment WHERE msgid = '<cleanup-cc@test>';")
sqlite3 -init /dev/null "$DB" <<'SQL'
.bail on
INSERT INTO patch (msgid, date, headers, submitter_id, project_id, name, archived)
SELECT '<cleanup-extra@test>', date, headers, submitter_id, project_id, 'Extra patch', archived
FROM patch WHERE msgid = '<cleanup-patch@test>';
INSERT INTO patch_comment (msgid, date, headers, submitter_id, patch_id)
SELECT '<cleanup-extra-comment@test>', date, headers, submitter_id,
       (SELECT id FROM patch WHERE msgid = '<cleanup-extra@test>')
FROM patch_comment WHERE msgid = '<cleanup-pc@test>';
SQL
extra_patch_id=$(sqlite3 -init /dev/null "$DB" "SELECT id FROM patch WHERE msgid = '<cleanup-extra@test>';")
assert_contains "$(printf 'n\n' | pw admin patch delete "$extra_patch_id")" "Aborted." "patch deletion cancellation"
pw admin patch delete -f "$extra_patch_id"
assert_eq 0 "$(sqlite3 -init /dev/null "$DB" "SELECT count(*) FROM patch_comment WHERE msgid = '<cleanup-extra-comment@test>';")" "patch deletion cascades to comments"
if pw admin person delete -f "$person_id" >"$WORKDIR/person-delete.out" 2>&1; then
	fail "referenced person deletion unexpectedly succeeded"
fi
assert_eq 1 "$(sqlite3 -init /dev/null "$DB" "SELECT count(*) FROM person WHERE id = $person_id;")" "referenced person preserved"
pw admin patch-comment delete -f "$pc_id"
pw admin cover-comment delete -f "$cc_id"
pw admin series delete -f "$series_id"
assert_eq 1 "$(sqlite3 -init /dev/null "$DB" "SELECT count(*) FROM patch WHERE id = $patch_id AND series_id IS NULL;")" "series deletion unlinks patch"
pw admin cover delete -f "$cover_id"
pw admin patch delete -f "$patch_id"
assert_eq 0 "$(sqlite3 -init /dev/null "$DB" "SELECT count(*) FROM patch_comment WHERE msgid = '<cleanup-cascade@test>';")" "patch deletion cascades to comments"
pw admin person delete -f "$person_id"
assert_eq 0 "$(sqlite3 -init /dev/null "$DB" "SELECT count(*) FROM person WHERE id = $person_id;")" "person deletion"
