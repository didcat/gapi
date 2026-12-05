.PHONY: build run up down test check integration clean

define load_env
if [ -f .env ]; then \
	set -- $${PORT+"PORT=$$PORT"} $${DATABASE_URL+"DATABASE_URL=$$DATABASE_URL"} \
		$${GAPI_TEST_DATABASE_URL+"GAPI_TEST_DATABASE_URL=$$GAPI_TEST_DATABASE_URL"}; \
	. ./.env || exit 1; \
	for setting do export "$$setting"; done; \
	export $(1); \
fi
endef

build:
	mkdir -p bin
	go build -o bin/gapi ./cmd/gapi

run: build
	@$(call load_env,PORT DATABASE_URL); exec ./bin/gapi

up:
	docker compose up --build --detach --wait

down:
	docker compose down

test:
	go test ./...

check: test
	go test -race ./...
	go vet ./...
	govulncheck ./...

integration:
	@$(call load_env,GAPI_TEST_DATABASE_URL); exec go test -count=1 -tags=integration ./...

clean:
	$(RM) bin/gapi
