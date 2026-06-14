.PHONY: build test vet clean

BIN ?= show-me

build:
	go build -trimpath -ldflags="-s -w" -o $(BIN) ./cmd/show-me

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -f $(BIN) show-me.exe main
