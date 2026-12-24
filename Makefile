BINARY := bwcheck
VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet fmt fmt-check check-fixtures srpm clean

build:
	mkdir -p bin
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/bwcheck

srpm:
	./packaging/build-srpm.sh

test:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@files=$$(gofmt -l .); if [ -n "$$files" ]; then echo "$$files"; exit 1; fi

check-fixtures: build
	./bin/$(BINARY) check --fail-on warning testdata/clean-minimal.html
	./bin/$(BINARY) check --fail-on warning --targets all testdata/clean-minimal.html
	rm -rf /tmp/bwcheck-fixtures && mkdir -p /tmp/bwcheck-fixtures
	./bin/$(BINARY) fix --out /tmp/bwcheck-fixtures \
		testdata/outreach-original.html \
		testdata/outreach-bulwark-safe.html \
		testdata/org-partnership-original.html \
		testdata/org-partnership-bulwark-safe.html
	./bin/$(BINARY) check --fail-on warning /tmp/bwcheck-fixtures/*.html
	./bin/$(BINARY) fix --out /tmp/bwcheck-fixtures/merged testdata/outreach-merged-broken.html
	@if ./bin/$(BINARY) check /tmp/bwcheck-fixtures/merged/outreach-merged-broken.html; then \
		echo "expected B009 duplicate warnings in merged fixture"; exit 1; \
	fi

clean:
	rm -rf bin dist coverage.out
