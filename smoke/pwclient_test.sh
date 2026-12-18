#!/usr/bin/env bash
# Patchwork - automated patch tracking system
# Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
#
# SPDX-License-Identifier: GPL-2.0-or-later

# Exercise the REST API with pwclient on random data from pw db generate.
# pwclient is much less tolerant than git-pw: it does not follow redirects on
# writes, it requires the next page to come first in Link headers and it
# expects all fields to be present even when they are not set.

. "$(dirname "$0")/_init.sh"

if ! command -v pwclient >/dev/null; then
	info "pwclient not installed"
	exit 125
fi

sql() {
	sqlite3 -init /dev/null "$DB" "$1"
}

# pwc <args>... runs pwclient and stores its stdout in OUT.
pwc() {
	OUT=$(xtrace pwclient "$@")
}

# check_list <where> <args>... verifies that pwclient list returns exactly the
# patches that match where, across all pages.
check_list() {
	local where="$1"
	shift
	pwc list -f '%{id}' "$@"
	assert_eq "$(sql "SELECT id FROM patch WHERE $where ORDER BY id")" \
		"$(printf '%s\n' "$OUT" | sort -n)" "patches where $where"
}

# --- setup -----------------------------------------------------------------

db_init
pw db generate --name pwc --series 40 --authors 8
pw admin user create -u admin -e admin@example.com < <(set_password)
pw admin maintainer add pwc admin
sqlite3 -init /dev/null "$DB" <<EOF
INSERT INTO auth_token (key, created, user_id)
SELECT '$TOKEN', datetime('now'), id
FROM auth_user WHERE username = 'admin';
EOF
http_start

mapfile -t IDS < <(sql "SELECT id FROM patch ORDER BY id LIMIT 3")
ID=${IDS[0]}
if [ "$(db_count patch)" -le 60 ]; then
	fail "not enough patches to have more than two pages"
fi

# --- tests -----------------------------------------------------------------

for path in api api/1.4; do
	section "pwclient on /$path"

	export PWCLIENTRC="$WORKDIR/pwclientrc"
	cat >"$PWCLIENTRC" <<-EOF
		[options]
		default = pwc

		[pwc]
		backend = rest
		url = http://$HTTP_ADDR/$path
		token = $TOKEN
	EOF
	sql "UPDATE patch SET archived = 0, commit_ref = NULL,
		state_id = (SELECT id FROM state WHERE slug = 'new')"
	sql "DELETE FROM ci_check"

	info "projects"
	pwc projects
	assert_contains "$OUT" pwc "project name"

	info "update patches"
	pwc update -s "Under Review" "${IDS[@]}"
	assert_eq 3 "$(db_count "patch p JOIN state s ON s.id = p.state_id
		WHERE s.slug = 'under-review'")" "patches under review"
	pwc update -a yes -c abcdef "$ID"
	assert_eq "1|abcdef" "$(sql "SELECT archived, commit_ref FROM patch WHERE id = $ID")" \
		"patch $ID"
	pwc update -a yes "${IDS[1]}"
	pwc update -a no "${IDS[1]}"
	assert_eq 0 "$(sql "SELECT archived FROM patch WHERE id = ${IDS[1]}")" \
		"patch ${IDS[1]} archived"

	info "list patches"
	check_list "1 = 1"
	check_list "archived = 1" -a yes
	check_list "archived = 0" -a no
	check_list "state_id = (SELECT id FROM state WHERE slug = 'under-review')" \
		-s "Under Review"
	series=$(sql "SELECT series_id FROM patch WHERE id = $ID")
	check_list "series_id = $series" -S "$series"
	msgid=$(sql "SELECT trim(msgid, '<>') FROM patch WHERE id = $ID")
	check_list "msgid = '<$msgid>'" -m "$msgid"
	hash=$(sql "SELECT hash FROM patch WHERE id = $ID")
	check_list "hash = '$hash'" -H "$hash"

	info "read a patch"
	pwc info "$ID"
	assert_contains "$OUT" "$msgid" "patch info"
	pwc info "${IDS[2]}"
	pwc view "$ID"
	assert_contains "$OUT" "$msgid" "patch view"
	rm -rf "$WORKDIR/download"
	mkdir "$WORKDIR/download"
	(cd "$WORKDIR/download" && xtrace pwclient get "$ID")
	grep -qF "$msgid" "$WORKDIR"/download/*.patch

	info "checks"
	pwc check-create -c ci/minimal -s success "$ID"
	pwc check-create -c ci/full -s warning -u http://ci.example.com/1 -d "some text" "$ID"
	assert_eq "ci/minimal|1|
ci/full|2|http://ci.example.com/1" \
		"$(sql "SELECT context, state, target_url FROM ci_check ORDER BY id")" "checks"
	pwc check-list "$ID"
	assert_contains "$OUT" ci/minimal "check list"
	assert_contains "$OUT" ci/full "check list"
	pwc check-get -f '%{context} %{state} %{user}' "$ID"
	assert_eq $'ci/minimal success admin\nci/full warning admin' "$OUT" "check get"
	pwc check-info "$ID" "$(sql "SELECT max(id) FROM ci_check")"
	assert_contains "$OUT" "some text" "check info"

	info "events"
	pwc event-list -p pwc -c check-created -f '%{id} %{category}'
	assert_contains "$OUT" check-created "event list"
	pwc event-list -p pwc -f '%{id}'
	assert_eq "$(db_count event)" "$(printf '%s\n' "$OUT" | grep -c .)" "event count"
done
