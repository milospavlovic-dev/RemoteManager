.PHONY: build test vet check installation dev-install

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

# Local dev binary (gitignored) — what `./remotemanager` in this repo runs.
build:
	go build -o remotemanager ./cmd/remotemanager

test:
	go test ./...

vet:
	go vet ./...

check: vet test build

# Installation/ holds only the finished RemoteManager-Installation-<version>.tar.gz
# (older ones are removed, so the newest is the only one there).
# Its contents are assembled in build/Installation/ (gitignored): the
# binary plus install.sh, uninstall.sh, README, DEPENDENCIES, .desktop and
# icon from packaging/. Unpacked it is an Installation/ folder, as before.
# Only run this when Go source or packaging/ actually changed: Go builds
# aren't byte-reproducible, so a no-op rebuild is pure diff noise in the
# committed tarball. amd64 only — cross-building the GTK (cgo) binary for
# arm64 needs an arm64 sysroot.
STAGE   := build/Installation
TARBALL := Installation/RemoteManager-Installation-$(VERSION).tar.gz
installation:
	rm -rf $(STAGE)
	rm -f Installation/RemoteManager-Installation*.tar.gz
	mkdir -p $(STAGE) Installation
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" \
		-o $(STAGE)/remotemanager-linux-amd64 ./cmd/remotemanager
	cp -p packaging/* $(STAGE)/
	tar -C build -czf $(TARBALL).tmp --owner=0 --group=0 --numeric-owner --mode='u+rwX,go=rX,-s' Installation
	mv $(TARBALL).tmp $(TARBALL)

# Installs the build/Installation/ contents on this machine, exactly as
# another machine would get them. Leaves ~/.config/remotemanager alone.
dev-install: installation
	$(STAGE)/install.sh
