# Viy guide

Details beyond the [README](../README.md).

## Pages

| Address | Who | What |
|---------|-----|------|
| `/` | everybody | groups, services, open incidents and announced maintenance |
| `/services/<number>` | everybody | one service: days, its incidents and maintenance, response time, status changes |
| `/events` | everybody | past status changes and resolved incidents |
| `/privacy` | everybody | what this browser keeps, and how to take it back |
| `/subscription` | from a letter | confirms or cancels a mail subscription |
| `/admin` | the administrator | everything is managed here, one tab per address |

A signed-in administrator has a button in the header that goes to the panel and back.

## Backup and forgotten password

The commands below run in the root of the clone.

The folder `data` holds the database and the certificate. Losing it means registering again and giving every agent a new key and fingerprint. To copy it:

    docker compose stop aggregator
    cp -a data "../viy-data-$(date +%Y%m%d-%H%M%S)"    # a new folder every time
    docker compose start aggregator

The aggregator also saves a copy of the database every day into `data/backups` and keeps the last 7. They lie on the same disk, so copy them elsewhere if the disk matters. To return to one, stop the aggregator, put the copy in place of `data/viy.db` and start it.

"Download configuration" under "Backups" at `/admin` gives groups, services, checks, statuses and the appearance as a file, without agent keys, passwords or tokens (an address you typed with a password in it stays as typed). Restoring replaces them with the file's (a file made before appearance existed leaves the present look), after copying the database to `data/backups/before-restore-*.db`. A service or status with the same number and name as an existing one keeps its history; checks of agents that do not exist are left without one.

Forgot the password? With mail set up (see [Mail](#mail-password-reset-and-subscriptions-by-mail)), use "Forgot password?" on the sign-in page. Without mail, remove the administrator, then register again with the secret from the log. Agents, their keys and your services stay.

    docker compose stop aggregator
    docker compose run --rm aggregator --reset-admin    # press Ctrl+C once it prints the secret
    docker compose up -d
    docker compose logs aggregator                      # use the newest secret

## Without Docker

Build the programs from a clone with Go and Node.js (see [Development](#development)):

    npm --prefix web ci
    npm --prefix web run build
    go build -ldflags "-X github.com/Vide0Master/viy/internal/version.Version=$(sh scripts/version.sh)" -o bin/ ./cmd/aggregator ./cmd/agent

Aggregator flags:

| Flag | Default | Meaning |
|------|---------|---------|
| `--grpc` | `:9443` | listener for agents (TLS) |
| `--web` | `127.0.0.1:8080` | listener for the status page (plain HTTP) |
| `--trusted-proxy` | | address or CIDR range of your reverse proxy; may be repeated |
| `--data` | `./data` | database, certificate and setup secret |
| `--public-address` | listener address, or machine name and port | `host:port` written into new agent configs |
| `--add-agent` | | create an agent with this name, print its key as lines of `.env` and exit; the aggregator must be stopped |
| `--reset-admin` | | delete the administrator and all sessions, then start as usual |
| `--version` | | print the version and exit |

While there is no administrator, every start writes a new setup secret to `data/setup-secret` and prints it to the console.

The agent takes `--config` (default: `viy-agent.yaml` next to the program) and `--version`. When the file is missing and `VIY_SERVER` is set, the agent makes it from `VIY_SERVER`, `VIY_TOKEN`, `VIY_FINGERPRINT` and `VIY_DOCKER`; once the file exists, it wins and the log says if a variable differs; only a server (with its fingerprint) or a key that the file leaves out is still taken from the variables. This is how the compose files work: the file is `agent-data/agent.yaml` in the clone. The environment variable `VIY_DISK_PATH` chooses the path whose file system is reported as the disk (default: the system disk).

## Agents

The block shown by "Add agent" is the whole config:

    server: myhost:9443
    token: viy_...
    fingerprint: sha256:...

The key is shown only once. "Revoke" deletes it and disconnects the agent at once. Its checks stay without an agent until you give them another one.

The settings file (with Docker, `agent-data/agent.yaml`):

    server: myhost:9443
    token: viy_...
    fingerprint: sha256:...
    interval: 1s          # how often server metrics are sent
    host:
      enabled: true       # server metrics: CPU, memory, disk
    checks:
      enabled: true
    docker:
      enabled: false
      socket: /var/run/docker.sock
      exclude: [database] # containers this agent does not look at

The cogwheel next to an agent at `/admin` shows what it reports. Once you save there, those settings win: the agent obeys them and rewrites its file (comments in it are not kept), and undoes edits made by hand while it is connected. Without a connection it follows its file and takes edits within seconds. "Leave to the agent" stops dictating. A new aggregator address or fingerprint is taken into use only after the agent has connected with it; otherwise it stays where it was and reports why. The key cannot be changed from the page: edit the file.

Whoever controls the aggregator controls the agent: it can make the agent connect to any address its machine can reach, and turn checks and Docker checks on, whatever the file says. Docker stays out of reach while the socket is not mounted.

### What a key is allowed

Of metrics the aggregator keeps only the three an agent measures. Each key may send 15000 messages at once, more than an agent saves up while cut off, and in the long run ten times what its checks call for; past that it is refused for ten minutes. The agent's address is shown under its settings, where the key can be tied to it. Behind NAT or Docker it is the address the aggregator sees.

## Services and statuses

"Add service" creates a service with one or more checks:

- **HTTP:** a GET request. It passes on any 2xx or 3xx code, or only on the code you name. Certificate verification can be turned off per check.
- **TCP:** passes when a connection to `host:port` opens in time.
- **Ping:** sends one ICMP echo to a name or an IP address (IPv4 if the name has one) and passes when the answer comes back in time. On Linux the agent needs leave to do that: `sysctl net.ipv4.ping_group_range` has to cover its group (`1 0` allows nobody; `0 2147483647` in a file under `/etc/sysctl.d` allows all). The Compose files use the host's network, so the host's setting counts. On Windows the agent must run as administrator.
- **TLS:** a TLS connection to `host:port` with a verified certificate (verification can be turned off), optionally expecting a piece of the first line the server sends.
- **DNS:** asks for an A, AAAA, CNAME, MX, TXT or NS record, optionally expecting a value, through the agent's resolver or one you name.
- **Docker:** passes while the named container runs and is not "unhealthy"; shows its state, restarts, CPU and memory. Container events start a check at once.

Each check has its own agent, interval (5–3600 s, default 30) and timeout (1–60 s, default 5).

Statuses are checked from top to bottom, and a check takes the first one whose condition holds: it passes, fails, is slower than a limit, or returns a listed HTTP code, a number of times in a row. The built-in ones are Down (3 failures), Slow (over 800 ms, 3 times), Certificate expires soon (fewer than 14 days, for TLS and HTTPS checks) and Operational, plus "On maintenance", which checks never set. You can change their names, icons, colours and conditions, add your own, and override thresholds for a single check. "No data" is shown whenever there are no fresh results.

A status can also be set by hand: click the status of a service on the "Services" tab. This works when there are no results at all. By default it is removed as soon as the checks pass again. An incident or maintenance that names the service takes precedence.

Groups, services and statuses are ordered by dragging the handle beside them: with a mouse, a finger, or the keyboard (space picks up, arrows move, space drops). A service can be dragged into another group. The order of the statuses is their priority.

The cogwheel of a group sets how the public page first shows it: expanded, collapsed, or expanded only while one of its services has a status above the chosen one in the list ("No data" and maintenance never open it). A visitor can still open and close groups, and a closed group says how it is doing as a whole: all working, some problems (something is slow or degraded), partly down (half or less is down), down (more than half), maintenance (all of it), or no data. These are the rules of the banner at the top of the page.

Visitors see only group names, service names, statuses and response times. Addresses, agents and error messages are shown to the administrator alone. A single check, or a warning status such as an expiring certificate, can also be hidden from visitors: the panel and Telegram still tell of it.

A service's name can have its own text for English, Ukrainian and Russian (the switches above the field); a language without one shows the main name. Once a service is saved, its settings also take a square logo, shown left of the name, and optionally another for the dark theme; its colours light the row from the left.

### Docker checks

They are off. For an agent in Docker, `sh viy.sh` turns them on and off: it asks at the first run and has a menu item later. By hand: set `VIY_DOCKER=true` and `VIY_DOCKER_GID` in `.env` (or allow Docker in the agent's settings at `/admin`), and uncomment the two lines in `docker-compose.yml` that add the group and mount the socket. Whoever can use that socket controls the whole server; the agent only reads container state.

## Appearance

The "Appearance" tab at `/admin` sets what everyone sees: the page title, one accent colour, a logo (with an optional one for the dark theme) and a banner on the public page. A picture of any size can be chosen: you place the frame (1:1 or 3:1 for the logo, 4:1 for the banner) and the browser cuts and shrinks it before sending. Animation is lost. The accent is adjusted where needed to stay readable. Each visitor picks light, dark or the system's theme.

Behind a reverse proxy, allow request bodies of 64 MB (`client_max_body_size` in nginx), or large pictures and configuration files are refused.

## History

Visitors see uptime bars for 30, 60 or 90 days (chosen under "History" at `/admin`; a phone shows 30) and, per service, a graph of the response time for 5 minutes to 90 days. A service can be set to show its status only. Every result is kept for 5 minutes, one point a minute for an hour, and one point an hour for as many days as set there. Once an hour everything older than that is deleted: the hours, the status changes (the last one of each service before that edge stays), resolved incidents with their updates, ended maintenance and the copies made before a restore. Open incidents stay until resolved. The finer points live in memory and are saved to `data/history.gob` on a normal stop. After a restart services show "No data" until new results arrive. Uptime is the share of known time a service was not down; days are counted in UTC. Each bar has the colour of the worst status of its day (worst by the order on the "Statuses" tab; maintenance shows only on a day with nothing else); point at it for the times, click it (or press Enter) for what happened.

`/events` lists past status changes and resolved incidents.

## Incidents and maintenance

An incident has a title, affected services and a series of updates; its latest update gives the stage. The text of an update can be corrected afterwards; its time and stage cannot, followers are not written to again, and the history of past days keeps the words it had. Unresolved incidents are counted in the banner and shown below the services. For each service choose the status it shows until the incident is resolved, or leave it "By checks".

Maintenance has a title, a description, a start, services with a status each ("On maintenance" unless you choose another) and deadlines. The page shows the first deadline; once it passes, the next one with its message; after the last one the maintenance ends. Without deadlines it lasts until you press "Finish now". "Show on the main page" holds the announcement back until a chosen time before the start. The main page counts what is going on in its status banner and shows the cards below the services. Maintenance does not count against uptime; a status set by an incident or by hand does.

While an incident or maintenance holds a status, Telegram says nothing about the service; what is still broken afterwards is reported then. If several apply, an incident wins over maintenance (the worst of several incidents), and both win over a status set by hand. Titles and texts are shown to visitors as typed, in one language. The text of an incident update and of a deadline message also appears in the history of the day.


## Mail, password reset and subscriptions by mail

Under "Mail" at `/admin` enter the SMTP server, or let Viy look for it from the sender address: it asks the domain, Mozilla's database of mail providers (which receives the domain name), DNS and the usual ports. Only the "PLAIN" way of signing in to the server is supported. "Address of this page" starts the links in letters, so it must be your public HTTPS address. "Forgot password?" sends a link that works once, for 30 minutes. "Sender name" signs the letters, "Viy" if empty.

With "Let visitors follow incidents and maintenance by mail" on, an open incident or announced maintenance has a "By mail" button. It opens a small window for the address; with "Remember this address on this device" the next subscription is sent at once. The visitor confirms from the first letter, then gets each incident update; for maintenance, its start, new messages, changed times and its end or cancellation. The address is deleted when the event ends, an unconfirmed one after a day; turning the option off or removing the mail settings deletes all of them. Times in letters are UTC. Addresses are not part of the exported configuration, but are in the daily database copies. Mind your provider's daily sending limit: one event takes at most 200 followers.

## Browser notifications

Turn on "Visitors may follow incidents and maintenance in their browser" on the "Notifications" tab. It is off at first and needs no mail server. The same events then have an "In browser" button: the visitor allows notifications and gets the news a mail follower would, without an address or a confirmation. Pressing the button again stops it.

- The page must be served over HTTPS (`localhost` works for trying it out).
- On iPhone and iPad it works only for a page added to the Home Screen.
- The aggregator sends through the browser maker's push service (Google, Mozilla, Apple, Microsoft), so it needs outgoing HTTPS. Addresses of other services are refused, so a browser using one cannot subscribe. The text is encrypted for the browser.
- A browser permits or refuses notifications for the whole site. The page cannot take a permission back; `/privacy` forgets the subscriptions.
- Turning the option off forgets every browser. The keys that sign messages are made once and kept in the database; without them (a lost `data` folder) visitors have to subscribe again.

## What connects where

| From | To | For |
|------|----|-----|
| agents | aggregator, port 9443 | everything an agent says and is told |
| agents | the things you check | the checks |
| visitors | the reverse proxy, HTTPS | the page |
| aggregator | your SMTP server | letters |
| aggregator | `api.telegram.org` | Telegram |
| aggregator | push services | browser notifications |
| aggregator | the mail domain, Mozilla's provider database, DNS | only while looking for mail settings |
| your browser | `api.github.com` | only when you press "Check for updates" |

## Issues

The "Issues" tab lists what is wrong now: an agent offline, put aside, coming from a wrong address or unable to apply its settings; the system disk of an agent's server fuller (its other disks are not watched), memory used more for five minutes running, or the processor busier for fifteen, than the limits set there (90%, 0 turns one off); an agent running a different version than the aggregator; mail, browser notifications or the Telegram bot failing; the daily copy of the database not made. Nothing is stored: a restart looks again. A failure of mail or push is forgotten after a day without another one.

To hear of them, press "Bind my chat" under "Telegram notifications" and send the code to the bot **in a private chat**; elsewhere it is not taken. A trouble is sent once it has lasted two minutes (a refused or flooding key at once), and again when it is over. After a restart what is still wrong is sent again. If the aggregator itself dies, nobody is told.

## Telegram notifications

1. Create a bot with [@BotFather](https://t.me/BotFather) and paste its token under "Telegram notifications" at `/admin`.
2. Press "Bind a chat" and send the shown `/bind@yourbot CODE` to a private chat with the bot, a group, a topic, or a channel where the bot is an administrator. The code works once, for ten minutes.
3. "Send a test" checks that messages arrive.

Changes of status are told with group, name and new status, in English, Ukrainian or Russian; changes that fall due together share one message, and the message about an outage is marked once the service has recovered. Addresses, agents and error messages are never sent to this chat. Outages and slowdowns are told as soon as the status says so; "No data" after more than a minute without an agent (longer while a connected agent is still collecting results). Restarts do not repeat what the chat already knows. While Telegram is unreachable Viy retries, and afterwards sends only what still differs. Nobody is told if the aggregator's own server dies.

Viy reads messages sent to the bot only while a binding code is waiting. Use a bot that no other program reads. The token is stored in the aggregator's database; treat its backups accordingly.

## Putting it on the internet

The web listener speaks plain HTTP. Put a reverse proxy with HTTPS in front of it. The Compose file already trusts a proxy on `127.0.0.1`; without Docker, say so with `--trusted-proxy 127.0.0.1`.

Signing in and registering are accepted only over HTTPS through a trusted proxy, or from the machine itself through localhost. The proxy must keep the `Host` header, set `X-Forwarded-For` and `X-Forwarded-Proto`, and not buffer `/api/stream`. Agents connect to port 9443 directly, not through this proxy. If a port forward makes agents use another port, set it under "Settings" at `/admin` ("External port"): the block shown for a new agent then has that port. This setting is not part of the exported configuration.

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

If the proxy runs elsewhere (another machine, a container), give the page an address the proxy can reach and name the proxy's address or network: `VIY_WEB` and `VIY_TRUSTED_PROXY` in `.env`, or `--web` and `--trusted-proxy`. Keep that port closed to everyone else. For a proxy in a container on the same server this is typically `VIY_WEB=172.17.0.1:8080` and `VIY_TRUSTED_PROXY=172.16.0.0/12`; check your Docker networks. The SSH tunnel above no longer applies then: register through the proxy.

## Your own changes to the compose file

`docker-compose.yml` in the root is your copy: updates never touch it. When the changelog says a file in `deploy` changed, copy it again. Put your own additions into `docker-compose.override.yml`.

## Versions and channels

A version ends with the commit and branch it was built from:

| Channel | You are on | Version |
|---------|-----------|---------|
| `release` | a tag, for example `git checkout v0.1.0` | `0.1.0+2c14069fbb0c` |
| `dev` | a branch, `release` or `dev` | `0.1.1-dev.4+2c14069fbb0c.dev` |

The branch `release` moves less often than `dev`; switch with `git switch dev`. On a tag `scripts/update.sh` pulls nothing, so the server stays at that version. Small features and fixes raise the third number; when many have gathered, the second one goes up. Keep agents no newer than the aggregator. Going back to an older version is not supported yet.

What changed is written in [CHANGELOG.md](../CHANGELOG.md), and GitHub makes the releases from it: the newest numbered section is the pre-release `vX.Y.Z-dev` while it is on `dev`, and becomes the release `vX.Y.Z` once merged into `release`. Nothing is built there.

"Check for updates" under "Version" at `/admin` shows the commits that appeared in the build's branch since it was made (for a build of a tag, in `release`). Nothing is checked or updated by itself, and the aggregator never contacts GitHub: your browser asks `api.github.com` when you press the button, so GitHub sees your address and the address of the page. A program built by hand without a version has nothing to compare.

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
    sh scripts/update_test.sh
    sh scripts/deploy_test.sh
    sh scripts/viy_test.sh
    sh scripts/release_test.sh
    go tool buf generate        # after editing proto/
    npm --prefix web run dev    # page with hot reload, proxies /api to 127.0.0.1:8080

Work happens on `dev`, and pull requests target it. `release` takes pull requests from `dev` only; after one is merged, GitHub tags it, publishes the notes and brings `dev` up to it. Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/). There are no cloud checks (the one workflow only tags and writes releases): run the ones above before pushing, and add to CHANGELOG.md what an owner would notice.
