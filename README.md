# Viy

Self-hosted monitoring: a central aggregator and agents on your servers.

Status: early development. Agents run HTTP and TCP checks, and a web page shows the current state of your services to everyone; you manage them at `/admin`. Interface in English, Ukrainian and Russian. It can tell a Telegram chat about status changes. History, charts and other check types are not there yet.

## Install with Docker

You need a Linux server with Docker and its Compose plugin. Images are built for amd64 and arm64.

    mkdir viy && cd viy
    curl -fsSLO https://raw.githubusercontent.com/Vide0Master/viy/release/deploy/aggregator/docker-compose.yml
    curl -fsSL -o .env https://raw.githubusercontent.com/Vide0Master/viy/release/deploy/aggregator/.env.example

Set `VIY_PUBLIC_ADDRESS` in `.env` to the address agents will connect to, for example `viy.example.com:9443`, and open TCP port 9443 in your firewall. Then start the aggregator:

    docker compose up -d
    docker compose logs aggregator

The log shows a setup secret. The status page listens on the server's loopback only, so for the first sign-in forward it to your computer:

    ssh -L 8080:127.0.0.1:8080 you@server

Open http://localhost:8080/admin and enter the secret, your email and a password. `/` is the page visitors see; signing in and everything you can change are at `/admin`. To reach the page from anywhere, see [Putting it on the internet](#putting-it-on-the-internet).

To watch the aggregator's own server, press "Add agent" at `/admin`, save the shown block as `viy-agent.yaml` next to `docker-compose.yml`, make it readable for the container's user only, and start the agent:

    sudo chown 65532 viy-agent.yaml && sudo chmod 400 viy-agent.yaml
    docker compose --profile agent up -d

The aggregator never checks anything itself. For checks from outside your servers, this agent is the one to use.

### An agent on another server

    mkdir viy-agent && cd viy-agent
    curl -fsSLO https://raw.githubusercontent.com/Vide0Master/viy/release/deploy/agent/docker-compose.yml

Press "Add agent" at `/admin`, save the shown block as `viy-agent.yaml` in this folder, then:

    sudo chown 65532 viy-agent.yaml && sudo chmod 400 viy-agent.yaml
    docker compose up -d

The agent uses the host network, so its checks can reach services of that server on `127.0.0.1`. The only file of the server it sees is `/etc/hostname`, through which it measures how full the system disk is.

### Updating, backup, forgotten password

Update to the newest build of your channel with one command (add `--profile agent` on the aggregator's server):

    docker compose up -d

The Compose files ask for a newer image every time they bring containers up, so this needs the registry to be reachable. A plain `docker compose restart` or a reboot keeps the version that is installed. To stay on one version, name it in `.env`, for example `VIY_TAG=0.0.1`. Installed with a Compose file without `pull_policy`? Download the new one first.

The volume `viy_data` holds the database and the certificate. Losing it means registering again and giving every agent a new key and fingerprint. To copy it:

    docker compose stop aggregator
    docker compose cp aggregator:/data "./viy-data-$(date +%Y%m%d-%H%M%S)"    # a new folder every time
    docker compose start aggregator

Forgot the password? Remove the administrator, then register again with the secret from the log. Agents, their keys and your services stay.

    docker compose stop aggregator
    docker compose run --rm aggregator --reset-admin    # press Ctrl+C once it prints the secret
    docker compose up -d
    docker compose logs aggregator                      # use the newest secret

## Without Docker

Each [release](https://github.com/Vide0Master/viy/releases) has archives for Linux (amd64, arm64) and Windows (amd64) with `viy-aggregator`, `viy-agent` and their licenses. Check the download:

    sha256sum -c SHA256SUMS --ignore-missing

Aggregator flags:

| Flag | Default | Meaning |
|------|---------|---------|
| `--grpc` | `:9443` | listener for agents (TLS) |
| `--web` | `127.0.0.1:8080` | listener for the status page (plain HTTP) |
| `--trusted-proxy` | | address or CIDR range of your reverse proxy; may be repeated |
| `--data` | `./data` | database, certificate and setup secret |
| `--public-address` | listener address, or machine name and port | `host:port` written into new agent configs |
| `--reset-admin` | | delete the administrator and all sessions, then start as usual |
| `--version` | | print the version and exit |

While there is no administrator, every start writes a new setup secret to `data/setup-secret` and prints it to the console.

The agent takes `--config` (default: `viy-agent.yaml` next to the program) and `--version`. The environment variable `VIY_DISK_PATH` chooses the path whose file system is reported as the disk (default: the system disk).

## Agents

The block shown by "Add agent" is the whole config:

    server: myhost:9443
    token: viy_...
    fingerprint: sha256:...

The key is shown only once. "Revoke" deletes it and disconnects the agent at once. Its checks stay without an agent until you give them another one.

Whoever controls the aggregator can make an agent connect to any address that agent's machine can reach. To forbid that on a machine, set this in its YAML:

    checks:
      enabled: false

## Services and statuses

"Add service" creates a service with one or more checks:

- **HTTP:** a GET request. It passes on any 2xx or 3xx code, or only on the code you name. Certificate verification can be turned off per check.
- **TCP:** passes when a connection to `host:port` opens in time.

Each check has its own agent, interval (5–3600 s, default 30) and timeout (1–60 s, default 5).

Statuses are checked from top to bottom, and a check takes the first one whose condition holds: it passes, fails, is slower than a limit, or returns a listed HTTP code, a number of times in a row. The built-in ones are Down (3 failures), Slow (over 800 ms, 3 times) and Operational. You can change their names, icons, colours and conditions, add your own, and override thresholds for a single check. "No data" is shown whenever there are no fresh results.

Visitors see only group names, service names and statuses. Addresses, agents and error messages are shown to the administrator alone.

Results are kept in memory: after a restart of the aggregator services show "No data" until new results arrive.

## Telegram notifications

1. Create a bot with [@BotFather](https://t.me/BotFather) and paste its token under "Telegram notifications" at `/admin`.
2. Press "Bind a chat" and send the shown `/bind@yourbot CODE` to a private chat with the bot, a group, a topic, or a channel where the bot is an administrator. The code works once, for ten minutes.
3. "Send a test" checks that messages arrive.

Each change of a service's status is one message with its group, name and new status, in English, Ukrainian or Russian. Addresses, agents and error messages are never sent. Outages and slowdowns are told as soon as the status says so; "No data" after more than a minute without an agent (longer while a connected agent is still collecting results). Restarts do not repeat what the chat already knows. While Telegram is unreachable Viy retries, and afterwards sends only what still differs. Nobody is told if the aggregator's own server dies.

Viy reads messages sent to the bot only while a binding code is waiting. Use a bot that no other program reads. The token is stored in the aggregator's database; treat its backups accordingly.

## Putting it on the internet

The web listener speaks plain HTTP. Put a reverse proxy with HTTPS in front of it. The Compose file already trusts a proxy on `127.0.0.1`; without Docker, say so with `--trusted-proxy 127.0.0.1`.

Signing in and registering are accepted only over HTTPS through a trusted proxy, or from the machine itself through localhost. The proxy must keep the `Host` header, set `X-Forwarded-For` and `X-Forwarded-Proto`, and not buffer `/api/stream`. Agents connect to port 9443 directly, not through this proxy.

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

If the proxy runs elsewhere (another machine, a container), give the page an address the proxy can reach and name the proxy's address or network: `VIY_WEB` and `VIY_TRUSTED_PROXY` in `.env`, or `--web` and `--trusted-proxy`. Keep that port closed to everyone else. For a proxy in a container on the same server this is typically `VIY_WEB=172.17.0.1:8080` and `VIY_TRUSTED_PROXY=172.16.0.0/12`; check your Docker networks. The SSH tunnel above no longer applies then: register through the proxy.

## Versions and channels

| Channel | Built from | Image tags | Version |
|---------|-----------|------------|---------|
| `release` | a tag `vX.Y.Z` on the `release` branch | `release`, `X.Y.Z` | `0.1.0` |
| `dev` | every push to the `dev` branch | `dev`, `X.Y.Z-dev.N` | `0.1.1-dev.4` |

Choose the channel or an exact version with `VIY_TAG` in `.env`. Small features and fixes raise the third number; when many have gathered, the second one goes up. Keep agents no newer than the aggregator. Going back to an older version is not supported yet.

The page tells the signed-in administrator when a newer version of the installed channel exists, with its notes; visitors see nothing of this, and nothing is updated by itself. For that the aggregator asks `api.github.com` for the list of releases a minute after starting and then every six hours, sending nothing but the program's name. Turn it off under "Version" at `/admin`. A local build without a version number never asks.

## Development

Requires Go 1.27 or newer and Node.js 24 or newer. Build the page first: it is embedded into the aggregator.

    npm --prefix web ci
    npm --prefix web run build
    go run ./cmd/aggregator
    go run ./cmd/agent --config viy-agent.yaml

Checks:

    go test ./...
    go vet ./...
    npm --prefix web test
    sh scripts/version_test.sh
    sh scripts/deploy_test.sh
    go tool buf generate        # after editing proto/
    npm --prefix web run dev    # page with hot reload, proxies /api to 127.0.0.1:8080

Work happens on `dev`, and pull requests target it. `release` only moves forward to a commit of `dev`. Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/); release notes are built from them.

## Security

Please report vulnerabilities privately, see [SECURITY.md](SECURITY.md).

## License

[GNU Affero General Public License v3.0](LICENSE). If you change Viy and let people use it over a network, you must offer them your source.
