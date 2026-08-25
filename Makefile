BINARY := cliradio

.PHONY: all build run test fmt vet install clean deps

all: build

deps:
	go mod tidy

build: deps
	go build -o $(BINARY) .

run: build
	./$(BINARY)

test:
	go test ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

install: deps
	go install .

clean:
	rm -f $(BINARY)
