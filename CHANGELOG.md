# Changelog

Written by hand: what an owner of a running Viy would notice. Newest first.

## 0.2.9 — 2026-12-12

- The admin uses one set of controls: buttons, icon buttons, dropdowns (menu opens below or above the list and animates that way), and names edited in place with a pencil; the language of a name is picked from a vertical plate.
- Telegram writes about incidents and maintenance: one message for each, pinned (the bot's note about the pin is deleted). Every update edits that message; when the incident is resolved or the maintenance is over, a new message says so and the old one is unpinned. Work not yet announced is not sent. The end message answers the first one, which is also rewritten to say it is over. A stage without text has no dash. Times in these messages show in the time zone and clock of whoever reads them. Pinning needs the right to pin in the chat; without it the message is still sent.
- A Docker check can be picked by name: the agent tells the aggregator which containers it sees (stopped ones too, up to 500, refreshed every 30 seconds), and the target field offers those that contain what you type. Typing a name by hand still works. Agents need this version to show the list.
- New Checks tab: every check of every service as a card (kind, target, agent, result), sortable by service or by kind. The kind, the target (a container has its own icon) and the agent are rounded blocks, left to right, also on the graphs of a service. "Hide from visitors" is now a switch inside each check, and "Visitors see" and the statuses visitors do not see moved to the Checks tab of the service; the "For visitors" tab is gone. Tags show an icon instead of "#".
- An agent can be renamed on the Agents tab: its key stays, its checks, settings and stored history follow the new name, and the agent reconnects by itself (the last few minutes of its live graph are lost).
- A service has one page in the admin panel instead of the settings window. Each check is a card with its graph, and its plates are controls: the kind and the agent are picked from a list, the address or container is typed. The other options of a check are under "Details", and one bar at the bottom saves or discards all edits of the page. Clicking the logo (or an icon of a picture when there is none) replaces it, the pencil by the name renames the service; both are saved at once. The gear of a service and of a group is gone: a group has a list for how it is shown and a pencil for its name right in its header, both saved at once.
- A service can be shown to visitors as "Status and days": the badge, the day bars with their cards and the page of the service with its status changes, but no response graph (the way the big status pages show most components). The table "As a list" under a graph is gone from the public page and from the check cards of the admin panel.
- A check card in the admin panel has a "Log" switch that replaces the graph with the runs of that check: OK, WARN or ERROR, the time, the latency, the code, the reason in words and the raw error text under it; identical runs in a row fold into one line with the span of time and the count. The last 200 runs of a check are kept in memory; warnings and errors are also stored (the same one at most every 5 minutes) and cleaned with the history retention. Visitors never see the log.

## 0.2.7 — 2026-12-09

- Telegram writes about incidents and maintenance: one message for each, pinned (the bot's note about the pin is deleted). Every update edits that message; when the incident is resolved or the maintenance is over, a new message says so and the old one is unpinned. Work not yet announced is not sent. Times in these messages show in the time zone and clock of whoever reads them. Pinning needs the right to pin in the chat; without it the message is still sent.
- Times and dates follow the system: a 12-hour or a 24-hour clock, and for English the American or the European order of the date.

## 0.2.6 — 2026-12-09

- Changing the tab of the admin panel moves the old one away and brings the new one in from the side the tab lies on: down the list, from below; up the list, from above.
- Telegram: binding a chat with `/bind` now removes the command and the bot's own note, and the page says whether the bot may delete messages in that chat.
- Incidents and maintenance on the public page look like those in the admin panel: a card with a pill for the time, services, and a line of stages with icons. An open incident has a faint orange light inside, above and below, and an orange border; maintenance has the same in the accent colour; the same in the admin panel.

## 0.2.5 — 2026-12-09

- One look for the admin panel: every tab has a title, a line of help and its main action at the top right; settings are cards with a title.
- Every row of switches (sub-tabs, periods, formats) has the sliding highlight of the side panel.
- All popups are alike: a card over a dimmed page with a title, a close button, a scrolling body and buttons at the bottom right. Choosing a file, the cropping of a picture, the settings of a service and the subscription of a visitor are popups too; choosing a file no longer takes the whole screen.

## 0.2.4 — 2026-12-09

- Tags: the administrator's own words for sets of services, on a new tab. In incidents, maintenance and templates a tag picks its services at once; a template keeps the tag itself.
- One status can be given to all the chosen services at once.

## 0.2.3 — 2026-12-09

- The incidents tab is rebuilt: incidents, maintenance and templates apart, forms in a window, an incident's updates as a line of stages, finished ones folded to one row.
- Templates for incidents and maintenance fill the form of a new one.
- Incidents have a new first stage, "Reported", for a trouble someone told of before anyone has looked into it. A new incident starts there.
- The text of an incident's update is corrected with a pencil after it.
- Endless text is refused or cut where it was still taken: check addresses, a DNS server, an aggregator address, lists of response codes, and what an agent says about itself and its failures.

## 0.2.2 — 2026-12-09

- Groups on the main page open and fold smoothly.
- A folded group says how it is doing as a whole: all working, some problems, partly down or down.
- Browser notifications are sent only through the browser makers' push services: before, anybody could name their own server and delay every subscriber.
- The text of an incident's update can be corrected in the panel. Letters already sent stay as they were.
- A new check: ping (ICMP). Update the agent that is to run it first: an older one reports the check as failed. On Linux see the guide if it says ping is not allowed.
- A new "Issues" tab: an agent offline or refused, a server's system disk or memory filling up or its processor busy for long (90% by default), an agent on a different version than the aggregator, mail, browser notifications, the Telegram bot or the daily copy of the database not working.
- The bot can tell you about these in a private chat of your own, bound with a code from the panel. They never go to the status chat.
- An agent's address is shown, and its key can be accepted from that address only.
- A stolen agent key can do less: only the known metrics are kept, and a key sending far more than its settings call for is put aside for ten minutes.

## 0.2.1 — 2026-12-09

- Incidents and maintenance can also be followed through browser notifications, which need HTTPS. Off until turned on in the Notifications tab.
- Following by mail opens a small window, which can remember the address on the device.
- A "Privacy" page forgets the remembered address and turns browser notifications off.
- A service's own page is laid out in cards: the days under its name, its open incidents and announced maintenance, the period picker with the graph, and status changes by day with how long each lasted.
- The cards of services under an incident or maintenance open the service's page, in the panel its history there.
- In the panel the history of a service and of an agent is laid out in the same cards, and the status banner stands only on the "Services" tab.
- A signed-in administrator has a header button to the panel and back to the public page.
- Moving between pages and between light and dark is animated lightly. Nothing moves where the system asks for less motion.
- The corners of the logo in the header are rounded.

## 0.2.0 — 2026-12-08

- Visitors can follow an incident or a maintenance by mail: they confirm from the letter, get every update, and their address is deleted when it ends. Off until turned on under "Mail".
- Letters about events are designed after the page, light by default and dark where the mail program allows.
- "Mail" has a sender name, "Viy" unless changed.
- Maintenance has a title. Work planned earlier asks for one when next saved.
- A service is edited in a dialog in the middle of the page, with tabs for its checks, its look and what visitors see.
- A check, or a warning status such as an expiring certificate, can be hidden from visitors: the admin and Telegram still tell of it.
- `sh viy.sh` can give the agent the Docker socket for Docker checks, and take it back, warning what that means.

## 0.1.3 — 2026-12-08

- The header no longer floats in a frame of its own: it lies on the page and turns to glass only while scrolling.
- Updating rebuilds only what changed: a new version alone now takes seconds to build.

## 0.1.2 — 2026-12-08

- `sh viy.sh` sets Viy up and manages it: it asks what the server runs, fills in `.env`, creates the agent `Local` beside the aggregator without signing in, takes the pasted key on a server with only an agent, and later updates or changes the branch.
- The aggregator can create an agent from the command line, `--add-agent`.
- Building an agent no longer builds the page.
- The key of a new agent can be shown and copied as lines for `.env` or as YAML.

## 0.1.1 — 2026-12-08

- "Settings" has an external port for agents, for when the port seen from outside differs from the one Viy listens on.

## 0.1.0 — 2026-12-08

- Active incidents and maintenance are counted in the status banner; their cards moved below the services.
- Maintenance can be announced on the main page only a chosen time before it starts.
- The chosen period of a graph stands out.
- Small grey captions are larger and easier to read, and the one lying on the light of a logo turns dark or white where grey would be lost.
- On a phone the uptime bars show the last 30 days, and a long title no longer pushes the header buttons to a second line.
- A service's logo stands before its name and lights its row from the left. Incidents and maintenance show their services as small cards with the logos, count how long an incident lasts and how long until maintenance starts or ends. The page is a little wider. Row banners are gone; a picture uploaded earlier is a logo.
- Outlines of cards and lines between rows are easier to see in both themes.
- A day bar is one colour, that of the worst status of the day; its card still tells the day by the hour.
- Day bars rise in a spike around the one pointed at, and the card of a day slides from bar to bar.
- Scrollbars take the accent colour, and the page no longer shifts when one appears.
- Choosing a file (pictures and the configuration) takes the whole screen, and the file can be dropped on it.
- Switches instead of tick boxes, and own number fields, sliders, colour picker and calendar.
- Fixed: a new service picture reaches the public page at once.
- Incidents and maintenance set a status for each affected service, which stays until the incident is resolved or the work is finished. A new built-in status, "On maintenance".
- Maintenance has no fixed end: it takes any number of deadlines, each later one with its own message, or none at all, and can be finished by hand.
- A status can be set by hand on the "Services" tab, by default until data returns.
- A day in the uptime bars shows its statuses by colour and time; a click grows the card to say what happened.
- Popups fade in and out.
- Drop-down lists look like the rest of the page (in browsers that allow it), and a day in the uptime bars opens a card with its numbers.
- A new look: soft cards, a frosted header, tabs and settings panel, the theme and language behind round buttons.
- Services can have a logo (with an optional one for the dark theme) and a name in English, Ukrainian and Russian. Behind a reverse proxy raise `client_max_body_size` to 64m.
- A dark theme, and an "Appearance" tab: page title, accent colour, logo and banner. Behind a reverse proxy raise `client_max_body_size`, see the README.
- Icons come from Tabler.
- Groups are blocks that can be collapsed on the public page, always or until something in them is wrong. Groups, services and statuses are ordered by dragging, which replaces the arrow buttons.
- History: uptime bars, a page and graph per service, a graph of each agent's server, past events at `/events`.
- New checks: TLS, DNS and Docker; a status for certificates that expire soon.
- Telegram: changes that happen together share a message, and an outage message is marked on recovery.
- Mail settings with detection of the server, and password reset by a link.
- Incidents and maintenance windows.
- Agent settings can be set at `/admin`. The agent keeps them in `agent-data/agent.yaml`; `VIY_SERVER`, `VIY_TOKEN`, `VIY_FINGERPRINT` and `VIY_DOCKER` only create that file.
- Nothing is kept for ever: status changes, resolved incidents, ended maintenance and copies made before a restore age out with "Keep history, days"; expired sessions and reset links are deleted.
- Container logs are limited to 10 MB.
- The admin is split into tabs with addresses of their own, `/admin/<tab>`.
- Daily database copies in `data/backups`; download and restore of the configuration.
- **`checks: enabled: false` in an agent's file no longer binds the aggregator:** settings saved at `/admin` override it.
- **Copy your compose file from `deploy` again**, and set `VIY_UID` and `VIY_GID` in `.env` on agent-only servers: the agent now runs as that user and needs the folder `agent-data`. With the old file the agent keeps working from `.env`, but settings set at `/admin` are lost when it restarts.
- Agents run HTTP and TCP checks; statuses and their conditions are editable.
- A public status page at `/`; signing in and all management at `/admin`.
- Telegram messages about status changes.
- "Check for updates" at `/admin` lists the commits newer than the installed build. The browser asks GitHub only when the button is pressed; the aggregator no longer contacts GitHub.
- Servers build Viy from a clone of the repository: copy one of `deploy/*.yml` to `docker-compose.yml` and `.env.example` to `.env`, then `sh scripts/update.sh`.
- Data lives in the folder `data` of the clone; the Docker agent takes its key from `.env`.
- Moving from the old `deploy/aggregator` layout: copy the data out of the volume `viy_data` into `data` before starting.
