.PHONY: check ci

check: ci

ci:
	@set -eu; \
	unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then printf 'Run gofmt on these files:\n%s\n' "$$unformatted"; exit 1; fi
	@set -eu; \
	moddir=$$(mktemp -d); \
	trap 'rm -rf "$$moddir"' EXIT; \
	trap 'exit 1' HUP INT TERM; \
	cp go.mod go.sum "$$moddir"; \
	export GOWORK=off; \
	go vet -mod=readonly -modfile="$$moddir/go.mod" ./...; \
	go build -mod=readonly -modfile="$$moddir/go.mod" ./...; \
	go test -mod=readonly -modfile="$$moddir/go.mod" -count=1 -v -race ./...
