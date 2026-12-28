# Agent guide

Read [CONTRIBUTING.md](CONTRIBUTING.md) before changing anything. It holds the
rules for code, tests, commits and change size.

## Commands

- `make check`: run every check; run it before and after committing
- `go run ./cmd/gitdue --version`: run the program
- `go test -race ./...`: run the tests only
- `golangci-lint run`: run the lint only
- `gofmt -w .`: format the code
