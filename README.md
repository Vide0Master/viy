# Viy

Self-hosted monitoring: a central aggregator and agents on your servers.

Status: early development. Today an agent sends CPU, memory and disk usage to the aggregator, which keeps the last 5 minutes in memory. Agents are managed in an admin panel (English, Ukrainian, Russian); charts and a public status page are not there yet.

## Try it

Requires Go 1.27 or newer and Node.js 24 or newer.

Build the admin panel (it is embedded into the aggregator), then start the aggregator:

    npm --prefix web ci
    npm --prefix web run build
    go run ./cmd/aggregator

| Flag | Default | Meaning |
|------|---------|---------|
| `--grpc` | `:9443` | listener for agents (TLS) |
| `--admin` | `127.0.0.1:8080` | listener for the admin panel (plain HTTP) |
| `--data` | `./data` | database, certificate and setup secret |
| `--public-address` | listener address, or machine name and port | `host:port` written into new agent configs |
| `--reset-admin` | | delete the administrator and all sessions, then start as usual |

The admin panel speaks plain HTTP. Keep it on 127.0.0.1 or on a VPN address, never on a public one.

### Register the administrator

While there is no administrator, every start writes a new setup secret to `data/setup-secret` and prints it to the console. Open http://127.0.0.1:8080, enter that secret, your email and a password.

Forgot the password? Stop the aggregator, start it once with `go run ./cmd/aggregator --reset-admin` and register with the secret it prints. Agents and their keys stay.

### Add an agent

Press "Add agent" in the panel and put the shown block into `viy-agent.yaml`:

    server: myhost:9443
    token: viy_...
    fingerprint: sha256:...

The key is shown only once. Then start the agent:

    go run ./cmd/agent --config viy-agent.yaml

"Revoke" deletes the key and disconnects the agent at once.

## Development

    go test ./...
    go vet ./...
    go tool buf generate        # after editing proto/
    npm --prefix web run dev    # panel with hot reload, proxies /api to 127.0.0.1:8080
