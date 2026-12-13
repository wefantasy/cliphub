.PHONY: bindings frontend test icons package clean

VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null || echo 0.0.1-dev)

bindings:
	./scripts/build_frontend.sh

frontend:
	./scripts/build_frontend.sh

test:
	go test -v ./internal/...

icons:
	go run scripts/gen_icons.go -src logo.png

package:
	./scripts/package.sh --version "$(VERSION)"

clean:
	rm -rf bin dist frontend/dist wails_windows_*.syso
