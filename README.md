# Viy

Self-hosted monitoring: a central aggregator and agents on your servers.

Status: early development. Today an agent sends CPU, memory and disk usage to the aggregator, which keeps the last 5 minutes in memory and serves them over HTTP. There is no UI yet.

## Try it

Requires Go 1.27 or newer.

Start the aggregator with a token of at least 16 characters:

    go run ./cmd/aggregator --agent myserver=change-me-to-a-long-random-token

It prints the certificate fingerprint. Create `viy-agent.yaml`:

    server: localhost:9443
    token: change-me-to-a-long-random-token
    fingerprint: sha256:<the printed value>

Start the agent:

    go run ./cmd/agent --config viy-agent.yaml

Look at the data (the HTTP API has no login yet, so keep it on 127.0.0.1):

    curl http://127.0.0.1:8080/api/agents
    curl "http://127.0.0.1:8080/api/agents/myserver/metrics?name=host.cpu.percent"
    curl -N http://127.0.0.1:8080/api/stream

## Development

    go test ./...
    go vet ./...
    go tool buf generate   # after editing proto/
