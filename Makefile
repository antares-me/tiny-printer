PREFIX ?= $(HOME)/.local
CONFIG_DIR ?= $(or $(XDG_CONFIG_HOME),$(HOME)/.config)/tp

.PHONY: build test install
build:
	CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags='-s -w' -o tp .
test:
	go test -buildvcs=false ./...
	go vet -buildvcs=false ./...
install:
	install -Dm755 tp "$(PREFIX)/bin/tp"
	@if test -f tp.json && ! test -e "$(CONFIG_DIR)/config.json"; then install -Dm600 tp.json "$(CONFIG_DIR)/config.json"; fi
