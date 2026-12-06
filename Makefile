.PHONY: build run up down test check integration clean

app_env := PORT DATABASE_URL ORIGIN RESEND_KEY MAIL_SENDER MAIL_DEFAULT_LOCALE VERIFICATION_TTL EXCHANGE_TTL SESSION_TTL \
	S3_ENDPOINT S3_REGION S3_BUCKET S3_ACCESS_KEY_ID S3_SECRET_ACCESS_KEY S3_PUBLIC_BASE_URL

define load_env
if [ -f .env ]; then \
	set -- $(foreach name,$(app_env) GAPI_TEST_DATABASE_URL,$${$(name)+"$(name)=$$$(name)"}); \
	. ./.env || exit 1; \
	for setting do export "$$setting"; done; \
	export $(1); \
fi
endef

build:
	mkdir -p bin
	go build -o bin/gapi ./cmd/gapi

run: build
	@$(call load_env,$(app_env)); exec ./bin/gapi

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
