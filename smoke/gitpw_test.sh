#!/usr/bin/env bash
# Patchwork - automated patch tracking system
# Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
#
# SPDX-License-Identifier: GPL-2.0-or-later

# Fuzz the REST API with git-pw against random data from pw db generate. Every
# round runs a random git-pw command. List results are checked against the
# database and writes are verified there. Set SEED to replay a run and ROUNDS
# to change its length.

. "$(dirname "$0")/_init.sh"

if ! git pw --version >/dev/null 2>&1; then
	info "git-pw not installed"
	exit 125
fi

: "${SEED:=$((RANDOM * 32768 + RANDOM))}"
: "${ROUNDS:=50}"
RANDOM=$SEED
info "SEED=$SEED ROUNDS=$ROUNDS"

sql() {
	sqlite3 -init /dev/null "$DB" "$1"
}

# pick <word>... sets PICK to one of the arguments. This does not run in
# a subshell so that $RANDOM follows the seeded sequence.
pick() {
	local words=("$@")
	PICK=${words[RANDOM % ${#words[@]}]}
}

# pick_sql <query> sets PICK to one of the rows returned by query.
pick_sql() {
	local rows
	mapfile -t rows < <(sql "$1")
	if [ "${#rows[@]}" -eq 0 ]; then
		fail "no rows: $1"
	fi
	pick "${rows[@]}"
}

VERSIONED="http://$HTTP_ADDR/api/1.4"
UNVERSIONED="http://$HTTP_ADDR/api"

# gitpw [--unversioned] <args>... runs git-pw and stores its stdout in OUT.
gitpw() {
	local server=$VERSIONED
	if [ "$1" = --unversioned ]; then
		server=$UNVERSIONED
		shift
	fi
	OUT=$(PW_SERVER=$server xtrace git pw "$@")
}

# csv_ids prints the values of a "git pw ... -f csv --column ID" output.
csv_ids() {
	printf '%s\n' "$OUT" | tail -n +2 | tr -d '"\r' | grep . || true
}

# check_list <table> <where> <limit> <page> verifies that the IDs listed in
# OUT are the expected number of rows matching where.
check_list() {
	local table="$1" where="$2" limit="$3" page="$4"
	local ids total want got matching
	ids=$(csv_ids | paste -sd,)
	total=$(sql "SELECT count(*) FROM $table WHERE $where")
	want=$((total - (page - 1) * limit))
	if [ "$want" -lt 0 ]; then
		want=0
	elif [ "$want" -gt "$limit" ]; then
		want=$limit
	fi
	got=$(csv_ids | grep -c . || true)
	assert_eq "$want" "$got" "$table count for $where"
	if [ -n "$ids" ]; then
		matching=$(sql "SELECT count(*) FROM $table WHERE $where AND id IN ($ids)")
		assert_eq "$got" "$matching" "$table rows matching $where"
	fi
}

pick_page() {
	pick 1 5 30 100 250
	LIMIT=$PICK
	pick 1 1 1 2 3
	PAGE=$PICK
	pick id -id name -name date -date
	SORT=$PICK
}

# --- setup -----------------------------------------------------------------

db_init
pw db generate --name fuzz --series 40 --authors 8
pw admin user create -u admin -e admin@example.com --admin < <(set_password)
pw admin maintainer add fuzz admin
sqlite3 -init /dev/null "$DB" <<EOF
INSERT INTO auth_token (key, created, user_id)
SELECT '$TOKEN', datetime('now'), id
FROM auth_user WHERE username = 'admin';
EOF
http_start

PROJ=$(sql "SELECT id FROM project WHERE linkname = 'fuzz'")
ADMIN=$(sql "SELECT id FROM auth_user WHERE username = 'admin'")
mapfile -t STATES < <(sql "SELECT slug FROM state")
PATCHES="SELECT id FROM patch WHERE project_id = $PROJ"

export PW_PROJECT=fuzz PW_TOKEN=$TOKEN GIT_PAGER=cat
DL="$WORKDIR/download"
mkdir -p "$DL"

# --- rounds ----------------------------------------------------------------

patch_list() {
	local args=() where="project_id = $PROJ" states=() subs=() i n

	n=$((RANDOM % 4))
	for ((i = 0; i < n; i++)); do
		pick "${STATES[@]}"
		states+=("'$PICK'")
		args+=(--state "$PICK")
	done
	if [ "$n" -eq 0 ]; then
		states=("'under-review'" "'new'")
	fi
	where+=" AND state_id IN (SELECT id FROM state WHERE slug IN ($(
		IFS=,
		echo "${states[*]}"
	)))"

	n=$((RANDOM % 3))
	for ((i = 0; i < n; i++)); do
		pick_sql "SELECT DISTINCT submitter_id FROM patch WHERE project_id = $PROJ"
		subs+=("$PICK")
		if ((RANDOM % 2)); then
			args+=(--submitter "$(sql "SELECT email FROM person WHERE id = $PICK")")
		else
			args+=(--submitter "$PICK")
		fi
	done
	if [ "$n" -gt 0 ]; then
		where+=" AND submitter_id IN ($(
			IFS=,
			echo "${subs[*]}"
		))"
	fi

	if ((RANDOM % 4 == 0)); then
		args+=(--delegate admin)
		where+=" AND delegate_id = $ADMIN"
	fi
	if ((RANDOM % 3 == 0)); then
		args+=(--archived)
		where+=" AND archived = 1"
	else
		where+=" AND archived = 0"
	fi
	if ((RANDOM % 6 == 0)); then
		pick_sql "SELECT hash FROM patch WHERE project_id = $PROJ"
		args+=(--hash "$PICK")
		where+=" AND hash = '$PICK'"
	fi
	if ((RANDOM % 4 == 0)); then
		pick "patch 1" "patch 0" "series 1" "series 2"
		args+=("$PICK")
		where+=" AND name LIKE '%$PICK%'"
	fi

	pick_page
	pick "" --unversioned
	gitpw $PICK patch list "${args[@]}" --limit "$LIMIT" --page "$PAGE" \
		--sort "$SORT" -f csv --column ID
	check_list patch "$where" "$LIMIT" "$PAGE"
}

series_list() {
	local args=() where="project_id = $PROJ" subs=() i n

	n=$((RANDOM % 3))
	for ((i = 0; i < n; i++)); do
		pick_sql "SELECT DISTINCT submitter_id FROM series WHERE project_id = $PROJ"
		subs+=("$PICK")
		if ((RANDOM % 2)); then
			args+=(--submitter "$(sql "SELECT email FROM person WHERE id = $PICK")")
		else
			args+=(--submitter "$PICK")
		fi
	done
	if [ "$n" -gt 0 ]; then
		where+=" AND submitter_id IN ($(
			IFS=,
			echo "${subs[*]}"
		))"
	fi
	if ((RANDOM % 4 == 0)); then
		pick "cover 1" "cover 2" "cover 3"
		args+=("$PICK")
		where+=" AND name LIKE '%$PICK%'"
	fi

	pick_page
	pick "" --unversioned
	gitpw $PICK series list "${args[@]}" --limit "$LIMIT" --page "$PAGE" \
		--sort "$SORT" -f csv --column ID
	check_list series "$where" "$LIMIT" "$PAGE"
}

patch_update() {
	local args=() ids=() id n i state="" archived="" delegate=0 ref=""

	n=$((RANDOM % 3 + 1))
	for ((i = 0; i < n; i++)); do
		pick_sql "$PATCHES"
		ids+=("$PICK")
	done
	if ((RANDOM % 3)); then
		pick "${STATES[@]}"
		state=$PICK
		args+=(--state "$state")
	fi
	if ((RANDOM % 2)); then
		pick true false yes no
		archived=$PICK
		args+=(--archived "$archived")
	fi
	# git-pw replaces the delegate name with its ID while updating the
	# first patch and fails to look it up for the next ones.
	if [ "$n" -eq 1 ] && ((RANDOM % 2 == 0)); then
		delegate=1
		args+=(--delegate admin)
	fi
	if ((RANDOM % 3 == 0)) || [ "${#args[@]}" -eq 0 ]; then
		ref=$(printf '%08x%08x' $RANDOM $RANDOM)
		args+=(--commit-ref "$ref")
	fi

	pick "" --unversioned
	gitpw $PICK patch update "${args[@]}" "${ids[@]}"

	for id in "${ids[@]}"; do
		if [ -n "$state" ]; then
			assert_eq "$state" "$(sql "SELECT s.slug FROM patch p
				JOIN state s ON s.id = p.state_id WHERE p.id = $id")" \
				"patch $id state"
		fi
		case "$archived" in
		true | yes) assert_eq 1 "$(sql "SELECT archived FROM patch WHERE id = $id")" \
			"patch $id archived" ;;
		false | no) assert_eq 0 "$(sql "SELECT archived FROM patch WHERE id = $id")" \
			"patch $id archived" ;;
		esac
		if [ "$delegate" = 1 ]; then
			assert_eq "$ADMIN" "$(sql "SELECT delegate_id FROM patch WHERE id = $id")" \
				"patch $id delegate"
		fi
		if [ -n "$ref" ]; then
			assert_eq "$ref" "$(sql "SELECT commit_ref FROM patch WHERE id = $id")" \
				"patch $id commit_ref"
		fi
	done
}

patch_read() {
	pick_sql "$PATCHES"
	local id=$PICK
	# git pw patch download --diff ID - writes to file descriptor 0
	# instead of 1, which fails when stdin is not writable.
	pick show mbox-stdout diff-tmp mbox-dir
	local op=$PICK
	pick "" --unversioned
	case "$op" in
	show)
		gitpw $PICK patch show "$id" -f csv
		assert_contains "$OUT" "\"$id\"" "patch show"
		;;
	mbox-stdout) gitpw $PICK patch download "$id" - ;;
	diff-tmp) gitpw $PICK patch download --diff "$id" ;;
	mbox-dir) gitpw $PICK patch download "$id" "$DL" ;;
	esac
}

series_read() {
	pick_sql "SELECT id FROM series WHERE project_id = $PROJ"
	local id=$PICK
	pick show stdout separate combined
	case "$PICK" in
	show)
		gitpw series show "$id" -f csv
		assert_contains "$OUT" "\"$id\"" "series show"
		;;
	stdout) gitpw series download "$id" - ;;
	separate) gitpw series download --separate "$id" "$DL" ;;
	combined) gitpw series download --combined "$id" "$DL" ;;
	esac
}

bundle_patches() {
	sql "SELECT count(*) FROM bundle_patch WHERE bundle_id = $1"
}

BUNDLE_NUM=0

bundle_op() {
	local bundle ids=() n i before
	if [ "$(sql "SELECT count(*) FROM bundle")" -eq 0 ]; then
		PICK=create
	else
		pick create add remove update show download list delete
	fi
	local op=$PICK
	if [ "$op" != create ]; then
		pick_sql "SELECT id FROM bundle"
		bundle=$PICK
	fi
	if [ "$op" = create ] || [ "$op" = add ]; then
		n=$((RANDOM % 4 + 1))
		for ((i = 0; i < n; i++)); do
			pick_sql "$PATCHES AND id NOT IN (SELECT patch_id
				FROM bundle_patch WHERE bundle_id = ${bundle:-0})"
			ids+=("$PICK")
		done
		mapfile -t ids < <(printf '%s\n' "${ids[@]}" | sort -un)
	fi

	case "$op" in
	create)
		BUNDLE_NUM=$((BUNDLE_NUM + 1))
		pick --public --private
		gitpw bundle create "$PICK" "fuzz-$BUNDLE_NUM" "${ids[@]}" -f csv
		bundle=$(sql "SELECT id FROM bundle WHERE name = 'fuzz-$BUNDLE_NUM'")
		assert_eq "${#ids[@]}" "$(bundle_patches "$bundle")" "bundle $bundle patches"
		if [ "$PICK" = --public ]; then
			assert_eq 1 "$(sql "SELECT public FROM bundle WHERE id = $bundle")" "bundle public"
		else
			assert_eq 0 "$(sql "SELECT public FROM bundle WHERE id = $bundle")" "bundle public"
		fi
		;;
	add)
		before=$(bundle_patches "$bundle")
		gitpw bundle add "$bundle" "${ids[@]}" -f csv
		assert_eq "$((before + ${#ids[@]}))" "$(bundle_patches "$bundle")" \
			"bundle $bundle patches"
		;;
	remove)
		before=$(bundle_patches "$bundle")
		if [ "$before" -lt 2 ]; then
			return
		fi
		pick_sql "SELECT patch_id FROM bundle_patch WHERE bundle_id = $bundle"
		gitpw bundle remove "$bundle" "$PICK" -f csv
		assert_eq "$((before - 1))" "$(bundle_patches "$bundle")" \
			"bundle $bundle patches"
		;;
	update)
		BUNDLE_NUM=$((BUNDLE_NUM + 1))
		gitpw bundle update --name "fuzz-$BUNDLE_NUM" "$bundle" -f csv
		assert_eq "fuzz-$BUNDLE_NUM" "$(sql "SELECT name FROM bundle WHERE id = $bundle")" \
			"bundle $bundle name"
		;;
	show)
		gitpw bundle show "$bundle" -f csv
		assert_contains "$OUT" "\"$bundle\"" "bundle show"
		;;
	download)
		gitpw bundle download "$bundle" -
		;;
	list)
		gitpw bundle list -f csv --column ID
		assert_eq "$(sql "SELECT count(*) FROM bundle")" "$(csv_ids | grep -c . || true)" \
			"bundle count"
		;;
	delete)
		gitpw bundle delete "$bundle"
		assert_eq 0 "$(sql "SELECT count(*) FROM bundle WHERE id = $bundle")" \
			"bundle $bundle deleted"
		;;
	esac
}

section "git-pw fuzzing"
for ((round = 1; round <= ROUNDS; round++)); do
	pick patch_list patch_list series_list patch_update patch_update \
		patch_read series_read bundle_op bundle_op
	info "round $round/$ROUNDS: $PICK"
	$PICK
done
info "SEED=$SEED"
