# Makefile: build the overlay first, because the Go binary embeds overlay/dist.

.PHONY: all overlay build test browser-test clean

all: build

overlay:
	cd overlay && npm ci && npm run build

build: overlay
	go build -o spritewright .

test:
	go vet ./...
	go test ./...
	cd overlay && npm run typecheck && npm test

# The real pages in headless Chrome. Set CHROME if it isn't in a usual place.
browser-test: build
	node --test scripts/png-alpha.test.mjs
	node scripts/browser-test.mjs ./spritewright

clean:
	rm -f spritewright
	find overlay/dist -mindepth 1 ! -name .gitkeep -exec rm -rf {} +
