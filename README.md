# Viy

Self-hosted monitoring: a central aggregator, agents on your servers, and a public status page. HTTP, TCP, TLS, DNS, ping and Docker checks, history with graphs, incidents and maintenance that visitors can follow by mail or in the browser, Telegram notifications; English, Ukrainian and Russian. Early development.

## Install

You need a Linux server with Docker, its Compose plugin and git. Viy is built on the server from this repository. Run the commands as the user that will own Viy's folders, one that may use Docker.

The folder [deploy](deploy) has one compose file for each kind of server. Copy the one you need into the root of the clone as `docker-compose.yml`:

| File | What the server runs |
|------|----------------------|
| [deploy/all.yml](deploy/all.yml) | the aggregator and an agent beside it: start here |
| [deploy/aggregator.yml](deploy/aggregator.yml) | the aggregator alone |
| [deploy/agent.yml](deploy/agent.yml) | an agent alone, on one more server |

## The quick way

    git clone -b dev https://github.com/Vide0Master/viy.git
    cd viy
    sh viy.sh

The first run asks what this server runs, fills in `.env` and starts Viy. With "everything" the agent beside the aggregator is created for you, named `Local`; an agent alone asks for the lines shown by "Add agent". Run `sh viy.sh` again to update, to change the branch, or to give the agent the Docker socket for Docker checks (it warns first: whoever can use that socket controls the server). The steps below do the same by hand.

## The main server

1. Get the code. The branch `dev` gets changes first and `release` after them.

       git clone -b dev https://github.com/Vide0Master/viy.git
       cd viy
       cp deploy/all.yml docker-compose.yml    # or deploy/aggregator.yml
       cp .env.example .env && chmod 600 .env

2. Fill in `.env`:
   - `VIY_UID` and `VIY_GID`: the output of `id -u` and `id -g`;
   - `VIY_PUBLIC_ADDRESS`: where other servers' agents will connect, for example `viy.example.com:9443`.

3. Build and start:

       sh scripts/update.sh

4. Register. Take the setup secret from the log:

       docker compose logs aggregator

   The page listens on the server's loopback only. Run `ssh -L 8080:127.0.0.1:8080 you@server` on your computer, open http://localhost:8080/admin and register with the secret. `/` is what visitors see; everything is managed at `/admin`.

5. With `deploy/all.yml`, give the agent on this server its key (until then it keeps restarting). Press "Add agent" at `/admin`, copy the lines `VIY_TOKEN` and `VIY_FINGERPRINT` (shown under ".env") into `.env`, and run `sh scripts/update.sh` again. Leave `VIY_SERVER` empty: this agent connects to `127.0.0.1:9443`.

6. To make the page public, put [HTTPS](#https) in front of it. For agents on other servers, open TCP port 9443 in your firewall.

## One more server

1. Press "Add agent" on the main server's `/admin`. The key is shown only once.

2. On the new server:

       git clone -b dev https://github.com/Vide0Master/viy.git
       cd viy
       cp deploy/agent.yml docker-compose.yml
       cp .env.example .env && chmod 600 .env

3. Fill in `.env`: `VIY_UID`, `VIY_GID`, and the three lines shown under ".env".

4. `sh scripts/update.sh`, then `docker compose logs agent` should say `connected to`. The agent needs no open incoming port.

At the first start an agent writes `agent-data/agent.yaml`; after that change the file, or the agent's settings at `/admin`. New values in `.env` are ignored, so to give an agent a new key, edit `token` in that file or delete the file and run `sh scripts/update.sh`.

## Update

    sh scripts/update.sh

It pulls your branch, rebuilds and restarts what changed. Update the aggregator first. A clone made from `release` moves over with `git switch dev && sh scripts/update.sh`. Back up the folders `data` (database, certificate, daily database copies) and `agent-data` (the agent's key): see the [guide](docs/guide.md#backup-and-forgotten-password).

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
        client_max_body_size 64m;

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

- [Guide](docs/guide.md): pages, backup, forgotten password, running without Docker, checks and statuses, subscriptions, what connects where, Telegram, versions, development
- [Changelog](CHANGELOG.md)
- [Security](SECURITY.md): please report vulnerabilities privately

## License

[GNU Affero General Public License v3.0](LICENSE). If you change Viy and let people use it over a network, you must offer them your source.
