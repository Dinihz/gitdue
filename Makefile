.PHONY: check format-check lint test size-check

check: format-check lint test size-check

# gofmt -l exits 0 even when files need formatting, so the output decides.
format-check:
	@unformatted_files="$$(gofmt -l .)" || exit 1; \
	if [ -n "$$unformatted_files" ]; then \
		echo "gofmt: these files need formatting:"; \
		echo "$$unformatted_files"; \
		exit 1; \
	fi

lint:
	golangci-lint run

test:
	go test -race ./...

size-check:
	@./scripts/check-size.sh
