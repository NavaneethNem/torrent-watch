GO ?= go
VERSION ?= 0.1.0

.PHONY: build test release

build:
	CGO_ENABLED=0 "$(GO)" build -trimpath -buildvcs=false -o torrent-watch .

test:
	CGO_ENABLED=0 "$(GO)" test ./...

release:
	GO="$(GO)" ./packaging/build-linux.sh "$(VERSION)" dist
