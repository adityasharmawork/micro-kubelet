.PHONY: build test test-integration lint run clean

build:
	go build -o bin/micro-kubelet ./cmd/micro-kubelet

test:
	go test ./internal/... -v -count=1

test-integration:
	go test ./internal/runtime/... -v -count=1 -tags=integration

lint:
	golangci-lint run ./...

run: build
	DOCKER_HOST=unix://$(HOME)/.docker/desktop/docker.sock ./bin/micro-kubelet --state-file=examples/desired_state.json --interval=5s

clean:
	rm -rf bin/
