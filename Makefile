BENCH_CPU ?= 1
BENCH_COUNT ?= 3

.PHONY: unit-test integration-test test benchmark lint

unit-test:
	go test -race -shuffle=on -count=1 -skip '^TestIntegration' ./...

integration-test:
	go test -race -shuffle=on -count=1 -run '^TestIntegration' ./...

test:
	go test -race -shuffle=on -count=1 ./...

benchmark:
	go test -run='^$$' -bench=. -benchmem -cpu=$(BENCH_CPU) -count=$(BENCH_COUNT) ./...

lint:
	go vet ./...
	golangci-lint run
