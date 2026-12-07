# Common tasks for tdmgo. `make build` produces ./tdmgo, run with `./tdmgo serve`.

.PHONY: build dev test check run migrate clean

# Build the frontend assets and the binary.
build: node_modules
	npm run build
	go build -o tdmgo .

# Frontend and Go in watch mode.
dev: node_modules
	npm run dev

# Go tests, including the race detector for the miner.
test:
	go test -race ./...

# Format, vet and lint everything CI checks.
check: node_modules
	@test -z "$$(gofmt -l .)" || (gofmt -l .; exit 1)
	go vet ./...
	npm run check

# Serve on the port from .env (SERVER_PORT overrides it).
run: build
	./tdmgo serve

# Create the SQLite schema.
migrate:
	go run . migrate

# Remove build output. Runtime data in storage/ stays.
clean:
	rm -f tdmgo
	rm -rf public/build

node_modules: package.json package-lock.json
	npm ci
	@touch node_modules
