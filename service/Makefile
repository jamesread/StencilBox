default: build

build:
	go build

test:
	go test ./...

lint:
	golangci-lint run ./...

# Check build configs and templates without building. Set CONFIG_DIR to check another config directory.
validate:
	go run . validate $(if $(CONFIG_DIR),--config-dir $(CONFIG_DIR))

.PHONY: default build test lint validate
