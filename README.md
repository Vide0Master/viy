# Viy

Self-hosted monitoring: a central aggregator, agents on your servers, and a public status page. HTTP and TCP checks, Telegram notifications; English, Ukrainian and Russian. Early development: no history or charts yet.

## Install

You need a Linux server with Docker, its Compose plugin and git. Viy is built on the server from this repository.

    git clone https://github.com/Vide0Master/viy.git
    cd viy
    cp deploy/aggregator/.env.example deploy/aggregator/.env

Set `VIY_PUBLIC_ADDRESS` in that file to the address agents will connect to (for example `viy.example.com:9443`) and open TCP port 9443. Then:

    sh scripts/update.sh aggregator
    (cd deploy/aggregator && docker compose logs aggregator)    # shows the setup secret

The page listens on the server's loopback only. For the first sign-in run `ssh -L 8080:127.0.0.1:8080 you@server` on your computer, open http://localhost:8080/admin and register with the secret. `/` is what visitors see; everything is managed at `/admin`.

## Agents

Press "Add agent" at `/admin` and save the shown block as `viy-agent.yaml` in `deploy/aggregator` (the aggregator's own server) or, in a clone on another server, in `deploy/agent`. Then, with that folder:

    sudo chown 65532 deploy/aggregator/viy-agent.yaml && sudo chmod 400 deploy/aggregator/viy-agent.yaml
    sh scripts/update.sh aggregator    # on another server: sh scripts/update.sh agent

## Update

    sh scripts/update.sh aggregator    # or: agent

It pulls your branch, rebuilds and restarts what changed. Update the aggregator first. Back up the volume `viy_data` (database and certificate): see the [guide](docs/guide.md#backup-and-forgotten-password).

## HTTPS

Put a reverse proxy in front of `127.0.0.1:8080`. It must keep the `Host` header, set `X-Forwarded-For` and `X-Forwarded-Proto`, and not buffer `/api/stream`. With Caddy:

    viy.example.com {
        reverse_proxy 127.0.0.1:8080 {
            flush_interval -1
        }
    }

## More

- [Guide](docs/guide.md): backup, forgotten password, running without Docker, checks and statuses, Telegram, nginx, versions, development
- [Changelog](CHANGELOG.md)
- [Security](SECURITY.md): please report vulnerabilities privately

## License

[GNU Affero General Public License v3.0](LICENSE). If you change Viy and let people use it over a network, you must offer them your source.
