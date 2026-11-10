# One entry point for every check. CI runs `make check`, and so does .githooks/pre-push.
COVERAGE_PROFILE := cover.out
REQUIRED_COVERAGE := 100.0%
GO_FILES = $(shell find . -name '*.go' -not -path './vendor/*')

.PHONY: check fmt vet lint vuln test coverage

check: fmt vet lint vuln coverage

fmt:
	@unformatted="$$(gofmt -l $(GO_FILES))"; \
	if [ -n "$$unformatted" ]; then echo "Not gofmt'd:"; echo "$$unformatted"; exit 1; fi

vet:
	go vet ./...

lint:
	go tool staticcheck ./...

vuln:
	go tool govulncheck ./...

test:
	go test -race -coverprofile=$(COVERAGE_PROFILE) ./...

coverage: test
	@total="$$(go tool cover -func=$(COVERAGE_PROFILE) | awk '/^total:/ {print $$3}')"; \
	if [ "$$total" != "$(REQUIRED_COVERAGE)" ]; then echo "Coverage is $$total, needs $(REQUIRED_COVERAGE)"; exit 1; fi; \
	echo "Coverage $$total"
