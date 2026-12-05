# Viy

Self-hosted monitoring: a central aggregator and agents on your servers.

Status: early development. Agents run HTTP and TCP checks, and one web page shows the current state of your services to everyone; signed in, you edit it in place. Interface in English, Ukrainian and Russian. History, charts, notifications and other check types are not there yet.

## Try it

Requires Go 1.27 or newer and Node.js 24 or newer.

Build the page (it is embedded into the aggregator), then start the aggregator:

    npm --prefix web ci
    npm --prefix web run build
    go run ./cmd/aggregator

| Flag | Default | Meaning |
|------|---------|---------|
| `--grpc` | `:9443` | listener for agents (TLS) |
| `--web` | `127.0.0.1:8080` | listener for the status page (plain HTTP) |
| `--trusted-proxy` | | address or CIDR range of your reverse proxy; may be repeated |
| `--data` | `./data` | database, certificate and setup secret |
| `--public-address` | listener address, or machine name and port | `host:port` written into new agent configs |
| `--reset-admin` | | delete the administrator and all sessions, then start as usual |

### Register the administrator

While there is no administrator, every start writes a new setup secret to `data/setup-secret` and prints it to the console. Open http://127.0.0.1:8080 on the same machine, press "Sign in", enter that secret, your email and a password.

Forgot the password? Stop the aggregator, start it once with `go run ./cmd/aggregator --reset-admin` and register with the secret it prints. Agents, their keys and your services stay.

### Add an agent

Press "Add agent" on the page and put the shown block into `viy-agent.yaml`:

    server: myhost:9443
    token: viy_...
    fingerprint: sha256:...

The key is shown only once. Then start the agent:

    go run ./cmd/agent --config viy-agent.yaml

"Revoke" deletes the key and disconnects the agent at once. Its checks stay without an agent until you give them another one.

The aggregator never checks anything itself. For checks from outside your servers, run an agent next to the aggregator.

Whoever controls the aggregator can make an agent connect to any address that agent's machine can reach. To forbid that on a machine, set this in its YAML:

    checks:
      enabled: false

### Services and statuses

"Add service" creates a service with one or more checks:

- **HTTP:** a GET request. It passes on any 2xx or 3xx code, or only on the code you name. Certificate verification can be turned off per check.
- **TCP:** passes when a connection to `host:port` opens in time.

Each check has its own agent, interval (5–3600 s, default 30) and timeout (1–60 s, default 5).

Statuses are checked from top to bottom, and a check takes the first one whose condition holds: it passes, fails, is slower than a limit, or returns a listed HTTP code, a number of times in a row. The built-in ones are Down (3 failures), Slow (over 800 ms, 3 times) and Operational. You can change their names, icons, colours and conditions, add your own, and override thresholds for a single check. "No data" is shown whenever there are no fresh results.

Visitors see only group names, service names and statuses. Addresses, agents and error messages are shown to the administrator alone.

Results are kept in memory: after a restart of the aggregator services show "No data" until new results arrive.

## Putting it on the internet

The web listener speaks plain HTTP. Put a reverse proxy with HTTPS in front of it and tell the aggregator its address:

    go run ./cmd/aggregator --trusted-proxy 127.0.0.1

Signing in and registering are accepted only over HTTPS through a trusted proxy, or from the machine itself through localhost. The proxy must keep the `Host` header, set `X-Forwarded-For` and `X-Forwarded-Proto`, and not buffer `/api/stream`. Agents connect to the `--grpc` port directly, not through this proxy.

Caddy:

    viy.example.com {
        reverse_proxy 127.0.0.1:8080 {
            flush_interval -1
        }
    }

nginx:

    server {
        listen 443 ssl;
        server_name viy.example.com;
        ssl_certificate     /etc/ssl/viy.crt;
        ssl_certificate_key /etc/ssl/viy.key;

        proxy_set_header Host              $host;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        location / {
            proxy_pass http://127.0.0.1:8080;
        }
        location /api/stream {
            proxy_pass http://127.0.0.1:8080;
            proxy_http_version 1.1;
            proxy_buffering off;
            proxy_read_timeout 1h;
        }
    }

If the proxy runs elsewhere (another machine, a container), give `--web` an address it can reach and name the proxy's address or network in `--trusted-proxy`. Keep that port closed to everyone else.

## Development

    go test ./...
    npm --prefix web test
    go vet ./...
    go tool buf generate        # after editing proto/
    npm --prefix web run dev    # page with hot reload, proxies /api to 127.0.0.1:8080
