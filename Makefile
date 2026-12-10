# Patchwork - automated patch tracking system
# Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
#
# SPDX-License-Identifier: GPL-2.0-or-later

PATCHWORK_VERSION ?= $(shell git describe --long --abbrev=8 --dirty 2>/dev/null || echo v4.0.0-rc16)
DATE_FMT = +%Y-%m-%d
ifdef SOURCE_DATE_EPOCH
DATE ?= $(shell date -u -d "@$(SOURCE_DATE_EPOCH)" "$(DATE_FMT)" 2>/dev/null || \
		date -u -r "$(SOURCE_DATE_EPOCH)" "$(DATE_FMT)" 2>/dev/null || \
		date -u "$(DATE_FMT)")
else
DATE ?= $(shell date "$(DATE_FMT)")
endif

GO ?= go
V ?= 0
ifeq ($V,1)
Q =
else
Q = @
endif

GO_LDFLAGS += -X main.Version=$(PATCHWORK_VERSION)
GO_LDFLAGS += -X main.Date=$(DATE)

.PHONY: all
all: pw

src = $(shell git ls-files ':!:*_templ.go' '*.go' '*.css' '*.templ')

pw: $(src)
	$(GO) generate ./...
	$(GO) build -trimpath -ldflags "$(GO_LDFLAGS)" -o pw ./cmd/pw

prefix ?= /usr
sysconfdir ?= /etc
unitdir ?= $(prefix)/lib/systemd/system
datadir ?= $(prefix)/share

installed := $(DESTDIR)$(prefix)/bin/pw
installed += $(DESTDIR)$(unitdir)/pw-http.service
installed += $(DESTDIR)$(unitdir)/pw-ingress.service
installed += $(DESTDIR)$(datadir)/bash-completion/completions/pw

$(DESTDIR)$(unitdir)/%.service: etc/%.service
	install -Dm644 $< $@

$(DESTDIR)$(datadir)/bash-completion/completions/%: etc/%.bash-completion
	install -Dm644 $< $@

$(DESTDIR)$(prefix)/bin/pw: pw
	install -Dm755 $< $@

.PHONY: install
install: $(installed)

.PHONY: uninstall
uninstall:
	rm -f $(installed)

PYTHON ?= python3

.PHONY: docs
docs:
	$Q if ! [ -x docs/.venv/bin/sphinx-build ]; then \
		set -xe && \
		$(PYTHON) -m venv docs/.venv && \
		docs/.venv/bin/pip install -q -r docs/requirements.txt; \
	fi
	docs/.venv/bin/sphinx-build --builder html --isolated \
		-Dextensions=reno.sphinxext \
		-Dproject=Patchwork \
		-Dcopyright="The Patchwork Contributors" \
		-Dauthor="The Patchwork Contributors" \
		-Dversion="$(PATCHWORK_VERSION)" \
		-Drelease="$(PATCHWORK_VERSION)" \
		-Dtoday="$(DATE)" \
		-Ddefault_role=code \
		-Dexclude_patterns=_build,.venv \
		-Dhtml_theme=sphinx_rtd_theme \
		docs docs/_build

# CI tooling lives in its own module (devtools/go.mod) to keep it out of the
# main go.mod. To update a tool version:
#   cd devtools && go get -tool <module>@<version> && go mod tidy
GO_TOOL = $(GO) tool -modfile=devtools/go.mod
import_reviser_flags ?= -rm-unused -project-name github.com/getpatchwork/patchwork -use-cache
license_exclude = *.md *.asc *.yaml docs/requirements.txt *.service CONTRIBUTORS LICENSE .* go.mod go.sum devtools/go.mod devtools/go.sum pkg/mail/testdata docs/deployment/nginx.conf docs/deployment/js_challenge.lua

.PHONY: test
test: pw
	$(GO) generate ./...
	$(GO) test ./...
	$Q for t in smoke/*_test.sh; do \
		echo "[smoke] $$t"; \
		"$$t"; \
		case "$$?" in \
		0|125) ;; \
		*) exit 1; ;;\
		esac; \
	done

.PHONY: lint
lint:
	$(GO) generate ./...
	@echo '[templ fmt]'
	$Q $(GO) tool templ fmt -fail . 2>&1 || { \
		echo 'error: templ files need reformatting'; \
		exit 1; \
	}
	@echo '[goimports-reviser]'
	$Q ! $(GO_TOOL) goimports-reviser $(import_reviser_flags) -list-diff -output stdout ./... | grep . || { \
		echo 'error: above files need import sorting'; \
		exit 1; \
	}
	@echo '[gofumpt]'
	$Q ! $(GO_TOOL) gofumpt -d . | grep ^diff || { \
		echo 'error: above files need reformatting'; \
		exit 1; \
	}
	@echo '[golangci-lint]'
	@$(GO_TOOL) golangci-lint run
	@echo '[license-check]'
	$Q ! git --no-pager grep -LF 'SPDX-License-Identifier: GPL-2.0-or-later' -- $(addprefix :!:,$(license_exclude)) || { \
		echo 'error: above files are missing license'; \
		exit 1; \
	}
	$Q ! git --no-pager grep -LF 'Copyright (C) The Patchwork Contributors' -- $(addprefix :!:,$(license_exclude)) || { \
		echo 'error: above files are missing copyright notice'; \
		exit 1; \
	}
	@echo '[white-space]'
	$Q git ls-files ':!:pkg/mail/testdata' | xargs devtools/check-whitespace
	@echo '[codespell]'
	$Q codespell *

.PHONY: format
format:
	$(GO) tool templ fmt .
	$(GO_TOOL) goimports-reviser $(import_reviser_flags) ./...
	$(GO_TOOL) gofumpt -w .

REVISION_RANGE ?= @{u}..

.PHONY: check-patches
check-patches:
	$Q devtools/check-patches $(REVISION_RANGE)

.PHONY: git-config
git-config:
	git config format.subjectPrefix "PATCH patchwork"
	git config sendemail.to "patchwork@lists.ozlabs.org"
	@mkdir -p .git/hooks
	@rm -f .git/hooks/commit-msg*
	ln -s ../../devtools/commit-msg .git/hooks/commit-msg

.PHONY: tag-release
tag-release:
	@cur_version=`sed -En 's/PATCHWORK_VERSION .* \|\| echo v([0-9].*)\>\)$$/\1/p' Makefile` && \
	next_version=`echo $$cur_version | awk -F. -v OFS=. '{$$(NF) += 1; print}'` && \
	read -rp "next version ($$next_version)? " n && \
	if [ -n "$$n" ]; then next_version="$$n"; fi && \
	set -xe && \
	sed -i "s/\<v$$cur_version\>/v$$next_version/" Makefile && \
	git commit -sm "patchwork: release v$$next_version" -m "`devtools/git-stats v$$cur_version..`" Makefile && \
	git tag -sm "`devtools/git-stats v$$cur_version..HEAD^`" "v$$next_version"
