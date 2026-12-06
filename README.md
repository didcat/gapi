# gapi

gapi is the shared HTTP API for didcat applications. Monitoring clients can use its authenticated probes to check whether the service responds and whether it can reach PostgreSQL.

## Quickstart

From the repository root, run these commands with Make and Docker Compose installed.

```sh
make up
docker compose ps
```

When `gapi` shows `healthy`, the API is ready at `http://127.0.0.1:8080`. To call a probe, issue a client key with the `metrics:read` scope.

Applications can register and sign in users with a single-use email link. [Passwordless registration](docs/registration.md) · [Full guide](docs/README.md)
