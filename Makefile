VERSION := $(shell git describe --always --dirty 2>/dev/null || echo dev)
RUN := cd server && MAIL_URL=log: SECURE=off

.PHONY: build web server dev run fixtures openapi test check fuzz e2e smooth load docker

build: web server

web:
	cd web && cargo bundle

server:
	cd server && go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/rokad ./cmd/rokad

run: build
	$(RUN) bin/rokad

dev:
	cd web && cargo bundle --dev
	$(RUN) go run ./cmd/rokad

fixtures:
	cd server && UPDATE=1 go test ./internal/api -run Fixtures

openapi:
	cd server && go run ./cmd/rokad openapi > ../openapi.json

test:
	cd server && go vet ./... && go test -race ./...
	cd web && cargo test --workspace

check:
	test -z "$$(gofmt -l server)"
	cd web && cargo fmt --all --check && cargo clippy --workspace --exclude rokad-app --all-targets && cargo clippy -p rokad-app --target wasm32-unknown-unknown

fuzz:
	cd server && go test ./internal/money -fuzz FuzzParse -fuzztime 60s
	cd server && go test ./internal/statement -fuzz FuzzRead -fuzztime 60s
	cd server && go test ./internal/statement -fuzz FuzzTidy -fuzztime 60s
	cd server && go test ./internal/passkey -fuzz FuzzRegister -fuzztime 60s
	cd server && go test ./internal/passkey -fuzz FuzzVerify -fuzztime 60s

e2e: build
	cd e2e && npm ci && npx playwright test

smooth:
	cd e2e && node smooth.js

load:
	cd server && go run ./cmd/load

docker:
	docker build -t rokad --build-arg VERSION=$(VERSION) .
