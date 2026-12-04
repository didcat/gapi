.PHONY: build run test check integration clean

build:
	mkdir -p bin
	go build -o bin/gapi ./cmd/gapi

run: build
	./bin/gapi

test:
	go test ./...

check: test
	go test -race ./...
	go vet ./...
	govulncheck ./...

integration:
	go test -count=1 -tags=integration ./...

clean:
	$(RM) bin/gapi
