# Makefile: build the overlay first, because the Go binary embeds overlay/dist.

.PHONY: all overlay build test clean

all: build

overlay:
	cd overlay && npm ci && npm run build

build: overlay
	go build -o spritewright .

test:
	go vet ./...
	go test ./...
	cd overlay && npm run typecheck && npm test

clean:
	rm -f spritewright
	find overlay/dist -mindepth 1 ! -name .gitkeep -exec rm -rf {} +
