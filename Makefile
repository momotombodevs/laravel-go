PACKAGES := $(filter-out tools,$(patsubst %/go.mod,%,$(wildcard */go.mod)))
MODULES := $(or $(MODULE),$(PACKAGES))
TOOL := go tool -modfile=$(CURDIR)/tools/go.mod
export GOWORK := off

.PHONY: check check-fast fmt test-scripts

check: test-scripts
	@for module in $(MODULES); do \
		echo "== $$module"; \
		(cd $$module && go mod tidy -diff && $(TOOL) golangci-lint fmt --diff && $(TOOL) golangci-lint run && go test -race ./... && $(TOOL) govulncheck ./...) || exit 1; \
	done

check-fast:
	@for module in $(MODULES); do \
		echo "== $$module"; \
		(cd $$module && go vet ./... && go test ./...) || exit 1; \
	done

fmt:
	@for module in $(MODULES); do (cd $$module && $(TOOL) golangci-lint fmt) || exit 1; done

test-scripts:
	@scripts/bump-version.test.sh
	@scripts/release.test.sh
