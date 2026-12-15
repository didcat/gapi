# gapi guide

Run gapi with Docker Compose or connect it to your own PostgreSQL instance. Applications can register users by email. Monitoring clients use scoped API keys. [Passwordless registration](registration.md) · [Route reference](routes.md) · [API key guide](api-keys.md)

## Run with Docker Compose

From the repository root, start the service with Make and Docker Compose.

```sh
make up
docker compose ps
```

`make up` builds gapi and waits for its authenticated readiness check. Compose publishes the API at `http://127.0.0.1:8080` and runs PostgreSQL 18 on the internal Compose network. Set `PORT` in the shell or in `.env` to change the published host port.

On first setup, the database container generates a password. After the API applies its migrations, the container issues a dedicated `compose-readiness` key with the `metrics:read` scope. The API container mounts the credentials volume read-only. Docker reads its key from `/run/gapi/probe-key`.

Issue a separate key for your client, then use it to make a request. [Issue an API key](api-keys.md#issue-a-key) · [Call a probe](routes.md)

When you finish, stop the stack.

```sh
make down
```

This removes the containers and network. The named volumes retain the database and credentials for the next `make up`. For a standalone gapi container, mount a file containing an issued `metrics:read` key at `/run/gapi/probe-key` with read access for UID 65534.

## Run with your own PostgreSQL instance

Use Make, Go 1.25 or newer, and a writable PostgreSQL primary with `pgcrypto` available. Create the application database and use a role that can apply the startup migrations, including enabling that extension.

On a fresh checkout, copy the example and edit the URLs for your instance. [Example environment file](../.env.example)

```sh
cp .env.example .env
```

| Setting                  | Used by            | Value                                                                                                                                  |
| ------------------------ | ------------------ | -------------------------------------------------------------------------------------------------------------------------------------- |
| `DATABASE_URL`           | `make run`         | Required `postgres://` or `postgresql://` URL for the application primary. The URL accepts pgx pool settings such as `pool_max_conns`. |
| `PORT`                   | `make run`         | Listener port from 1 to 65535. Defaults to 8080.                                                                                       |
| `GAPI_TEST_DATABASE_URL` | `make integration` | URL for a separate disposable database.                                                                                                |

For registration, also set the public API origin and Resend delivery settings. [Email configuration](registration.md#configure-delivery-and-lifetimes)

Put `PORT` and `DATABASE_URL` in the production section of `.env` and the test URL in the testing section. Single-quote the URLs. Settings exported in the shell take precedence.

```sh
make run
```

You can also supply the application URL directly.

```sh
DATABASE_URL=postgresql://localhost/gapi make run
```

## Startup and shutdown

Before opening the HTTP listener, gapi connects to PostgreSQL and applies pending embedded SQL files in filename order. Concurrent launches use the same PostgreSQL advisory lock. Schema changes and their `schema_migrations` entries commit together. If a migration fails, PostgreSQL rolls back that batch and gapi exits. After correcting the failure, restart gapi to retry.

For a schema change, add the next numbered SQL file and rebuild the binary. [Migration files](../internal/postgres/migrations/)

SIGINT and SIGTERM allow active HTTP requests up to ten seconds to finish.

## Build and test

| Command                | What it does                                                                                                         |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `make` or `make build` | Build `bin/gapi`.                                                                                                    |
| `make test`            | Run the Go unit tests.                                                                                               |
| `make check`           | Run the unit tests, race detector, vet and vulnerability scan. Requires `govulncheck` on `PATH`.                     |
| `make integration`     | Run the tagged integration suite against `GAPI_TEST_DATABASE_URL`.                                                   |
| `sh tests/compose.sh`  | Start a disposable Compose project and check readiness, outage behavior, persistence and revocation across restarts. |
| `make clean`           | Remove the built binary.                                                                                             |

You can supply the integration database URL on the command line.

```sh
GAPI_TEST_DATABASE_URL=postgresql://localhost/gapi_test make integration
```
