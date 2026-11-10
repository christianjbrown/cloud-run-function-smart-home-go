# `make check` is everything, and .githooks/pre-push runs it. CI runs `make ci`: the same checks
# minus vendor-check, which has to download the private christianjbrown modules and so needs
# credentials CI does not have. CI builds from vendor/, and Go refuses a vendor/ that does not
# match go.mod, so a forgotten `go mod vendor` still fails there.
COVERAGE_PROFILE := cover.out
REQUIRED_COVERAGE := 100.0%
GO_FILES = $(shell find . -name '*.go' -not -path './vendor/*')
# cmd/local only builds with this tag, so vet and staticcheck pass it to look at it too.
LOCAL_TAG := local

.PHONY: check ci fmt vet lint vuln vendor-check test coverage start

check: vendor-check ci

ci: fmt vet lint vuln coverage

fmt:
	@unformatted="$$(gofmt -l $(GO_FILES))"; \
	if [ -n "$$unformatted" ]; then echo "Not gofmt'd:"; echo "$$unformatted"; exit 1; fi

# The private christianjbrown modules are vendored so Cloud Build needs no GitHub token.
# Fail if vendor/ is not exactly what go.mod asks for.
vendor-check:
	go mod verify
	go mod vendor
	@git diff --quiet --exit-code -- vendor || { echo "vendor/ is out of date: run go mod vendor and commit it"; exit 1; }
	@test -z "$$(git status --porcelain -- vendor)" || { echo "vendor/ has untracked files: run go mod vendor and commit it"; exit 1; }

vet:
	go vet -tags $(LOCAL_TAG) ./...

lint:
	go tool staticcheck -tags $(LOCAL_TAG) ./...

vuln:
	go tool govulncheck ./...

test:
	go test -race -coverprofile=$(COVERAGE_PROFILE) ./...

coverage: test
	@total="$$(go tool cover -func=$(COVERAGE_PROFILE) | awk '/^total:/ {print $$3}')"; \
	if [ "$$total" != "$(REQUIRED_COVERAGE)" ]; then echo "Coverage is $$total, needs $(REQUIRED_COVERAGE)"; exit 1; fi; \
	echo "Coverage $$total"

# Serve the function on http://localhost:8080 with the variables in .local.env.
start:
	set -a && . ./.local.env && set +a && FUNCTION_TARGET=Run go run -tags $(LOCAL_TAG) ./cmd/local
