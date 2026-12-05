# Changelog

Written by hand: what an owner of a running Viy would notice. Newest first.

## Unreleased

- Agents run HTTP and TCP checks; statuses and their conditions are editable.
- A public status page at `/`; signing in and all management at `/admin`.
- Telegram messages about status changes.
- "Check for updates" at `/admin` lists the commits newer than the installed build. The browser asks GitHub only when the button is pressed; the aggregator no longer contacts GitHub.
- Servers build Viy from a clone of the repository: copy one of `deploy/*.yml` to `docker-compose.yml` and `.env.example` to `.env`, then `sh scripts/update.sh`.
- Data lives in the folder `data` of the clone; the Docker agent takes its key from `.env`.
- Moving from the old `deploy/aggregator` layout: copy the data out of the volume `viy_data` into `data` before starting.
