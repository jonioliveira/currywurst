.PHONY: build test lint bench docker run clean

build:
	go build -o currywurst ./cmd/server

test:
	go test -race ./...

lint:
	golangci-lint run ./...

bench:
	go test -bench=. -benchmem ./...

docker:
	docker build -t currywurst .

run:
	go run ./cmd/server

clean:
	rm -f currywurst currywurst-server loadtest
