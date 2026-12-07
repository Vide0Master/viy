# Viy

Self-hosted monitoring: a central aggregator, agents on your servers, and a public status page. HTTP, TCP, TLS, DNS and Docker checks, history with graphs, incidents and maintenance, Telegram notifications; English, Ukrainian and Russian. Early development.

## Install

You need a Linux server with Docker, its Compose plugin and git. Viy is built on the server from this repository.

    git clone https://github.com/Vide0Master/viy.git
    cd viy

Copy one compose file into the root, depending on what this server runs, and the example settings:

    cp deploy/all.yml docker-compose.yml           # aggregator and an agent beside it
    cp deploy/aggregator.yml docker-compose.yml    # aggregator only
    cp deploy/agent.yml docker-compose.yml         # agent only, for one more server

    cp .env.example .env && chmod 600 .env

Fill in `.env` (its comments say what goes where), then:

    sh scripts/update.sh

## First sign-in

    docker compose logs aggregator    # shows the setup secret

The page listens on the server's loopback only. Run `ssh -L 8080:127.0.0.1:8080 you@server` on your computer, open http://localhost:8080/admin and register with the secret. `/` is what visitors see; everything is managed at `/admin`.

## Agents

Press "Add agent" at `/admin` and copy the shown values into `.env` of the server that runs the agent, then run `sh scripts/update.sh` there. With `deploy/all.yml` the agent keeps restarting until its key is filled in. At the first start the agent writes `agent-data/agent.yaml`; after that change the file, or the agent's settings at `/admin`; new values in `.env` are ignored, so to give an agent a new key, edit `token` in that file or delete it and run `sh scripts/update.sh`.

## Update

    sh scripts/update.sh

It pulls your branch, rebuilds and restarts what changed. Update the aggregator first. To follow another branch: `git switch dev && sh scripts/update.sh`. Back up the folders `data` (database, certificate, daily database copies) and `agent-data` (the agent's key): see the [guide](docs/guide.md#backup-and-forgotten-password).

## HTTPS

Put a reverse proxy in front of `127.0.0.1:8080`. It must keep the `Host` header, set `X-Forwarded-For` and `X-Forwarded-Proto`, and not buffer `/api/stream`. With Caddy:

    viy.example.com {
        reverse_proxy 127.0.0.1:8080 {
            flush_interval -1
        }
    }

With nginx:

    server {
        listen 443 ssl;
        server_name viy.example.com;
        ssl_certificate     /etc/ssl/viy.crt;
        ssl_certificate_key /etc/ssl/viy.key;

        proxy_set_header Host              $host;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        # pictures, and configuration files that hold them
        client_max_body_size 40m;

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

A proxy elsewhere (another machine, a container) needs `VIY_WEB` and `VIY_TRUSTED_PROXY` in `.env`: see the [guide](docs/guide.md#putting-it-on-the-internet).

## More

- [Guide](docs/guide.md): backup, forgotten password, running without Docker, checks and statuses, Telegram, versions, development
- [Changelog](CHANGELOG.md)
- [Security](SECURITY.md): please report vulnerabilities privately

## License

[GNU Affero General Public License v3.0](LICENSE). If you change Viy and let people use it over a network, you must offer them your source.
