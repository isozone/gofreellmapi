.PHONY: build run vet test web webbuild static docker
build:
	go build -o bin/gofreellmapi ./cmd/gofreellmapi
run: build
	./bin/gofreellmapi
vet:
	go vet ./... && gofmt -l .
test:
	go test ./...
web:
	cd web && npm install && npm run dev
webbuild:
	cd web && npm install && npm run build
# build the dashboard, then run the gateway serving it from web/dist
static: webbuild build
	STATIC_DIR=web/dist ./bin/gofreellmapi
docker:
	docker build -t gofreellmapi:local .
