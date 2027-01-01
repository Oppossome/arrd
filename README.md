# arrd

A self-hosted media manager for movies and TV, in one program. arrd finds releases on the indexers you configure, downloads them with a built-in torrent engine, and imports them into your library folders.

## Built with AI assistance

Much of this project was written with the help of AI coding tools. A person directed and reviewed the changes, but expect bugs and rough edges, and read the code before relying on it for anything important.

## Screenshots

![Trailer: finding a movie, picking a release, and arrd downloading and importing it](docs/screenshots/arrd-trailer.webp)

| Discover | Shows | Downloads | Releases |
| --- | --- | --- | --- |
| [![Movie recommendations and trending titles](docs/screenshots/discover.png)](docs/screenshots/discover.png) | [![A show with its seasons and episodes](docs/screenshots/show.png)](docs/screenshots/show.png) | [![Running downloads, with a failed one on top](docs/screenshots/downloads.png)](docs/screenshots/downloads.png) | [![Search results for a movie, with rejected releases marked](docs/screenshots/releases.png)](docs/screenshots/releases.png) |

<sub>The titles, artwork and releases shown are made up.</sub>

## Features

- **Discover and track.** Browse and add titles from TMDB, and see which movies and episodes are still missing.
- **Start with what you have.** arrd scans your library folders and adds the movies and shows it recognizes, without moving or renaming a file.
- **Search automatically or by hand.** arrd syncs RSS feeds and searches regularly for what's missing. It waits for a movie's digital release, because earlier copies are usually fake. You can also pick a release yourself, or add your own magnet link or `.torrent` file.
- **Download without a separate client.** Torrent traffic can be confined to a WireGuard tunnel: a static config, or Private Internet Access with port forwarding.
- **Recover from bad releases.** When a release arrd picked stalls for 6 hours or contains no usable video, arrd tries the next best one.
- **Share it.** Give others accounts of their own: they browse and request titles, and you approve them.
- **Work with Seerr apps.** Apps made for Seerr, Overseerr or Jellyseerr can search, request and follow titles in arrd.
- **Import and keep seeding.** Files are renamed into your library by hardlink, copy or move. Seeding can stop at a ratio or time, and upload speed can be limited. Plex and Jellyfin can be told to rescan.

## Quick start

### Docker

Save this as `compose.yaml`:

```yaml
services:
  arrd:
    image: ghcr.io/oppossome/arrd:latest
    user: "1000:1000" # the owner of the folders below
    ports:
      - "8484:8484"
    volumes:
      - ./data:/data # database and settings: back this up
      - /srv/media:/media # downloads and library together
    stop_grace_period: 30s
    restart: unless-stopped
```

1. Run `mkdir data`, so that the folder belongs to you and not to root.
2. Run `docker compose up -d`, then `docker compose logs arrd` to find the setup link.
3. Open the link. On another machine, replace `127.0.0.1` in it with the server's address.
4. Choose download and library folders under `/media`. Files are only hardlinked, rather than copied, within one mounted folder.

With rootless Docker, use `user: "0:0"`: your own user is root inside the container.

### Binary

Download the Linux build (amd64 or arm64) from [Releases](https://github.com/Oppossome/arrd/releases), unpack it and run `./arrd`. Open the setup link that it logs.

### From source

You need Go and Node.js 22.

```sh
make run
```

This builds the web UI and starts arrd on <http://127.0.0.1:8484>. Open the setup link that it logs.

To build the binary without running it:

```sh
cd web && npm ci && npm run build && cd ..
go build ./cmd/arrd
```

## Configuration

The setup link contains a one-time token. It leads you through setting an admin password, library folders, TMDB access, an optional VPN and indexers. Everything else is configured in the web UI, which can also be served on your LAN as `arrd.local`.

There is no config file, only these startup options:

| Flag               | Environment variable   | Default                                         |
| ------------------ | ---------------------- | ----------------------------------------------- |
| `-data-dir`        | `ARRD_DATA_DIR`        | `$XDG_DATA_HOME/arrd`, or `~/.local/share/arrd` |
| `-listen`          | `ARRD_LISTEN`          | `127.0.0.1:8484`                                |
| `-seerr-listen`    | `ARRD_SEERR_LISTEN`    | none                                            |
| `-definitions-dir` | `ARRD_DEFINITIONS_DIR` | `DATA-DIR/definitions`                          |
| `-log-level`       | `ARRD_LOG_LEVEL`       | `info`                                          |

## Users

The account made during setup is `admin`. Add others under **Settings → Users**:

- **Admins** can do everything.
- **Requesters** browse and request titles. Nothing they ask for is searched for until an admin approves it on the **Requests** page, unless you switch on auto-approve for them.

If you are upgrading, your old password now belongs to `admin`.

## Seerr apps

arrd answers the parts of the [Seerr](https://github.com/seerr-team/seerr) API that apps built for it commonly use, such as dashboards, chat bots and mobile apps. In the app, enter:

- **URL:** arrd's address followed by `/seerr`, for example `http://192.168.1.10:8484/seerr`.
- **API key:** the one from arrd's settings, which acts as the first admin. Apps that sign in instead take an arrd username (or `username@arrd.local`) and its password.

This needs no extra options, also in Docker.

### Apps that only accept a host and port

Some apps, such as Home Assistant and Requestrr, have no place for `/seerr`. Give them a port of their own, which serves only the Seerr API. In Docker, add this to `compose.yaml` and run `docker compose up -d`:

```yaml
services:
  arrd:
    # ...as above, plus:
    environment:
      ARRD_SEERR_LISTEN: "0.0.0.0:5055"
    ports:
      - "8484:8484"
      - "5055:5055" # Seerr API
```

Without Docker, start arrd with `-seerr-listen 0.0.0.0:5055`.

In the app, enter the server's address, port 5055 and the API key. If Seerr already uses port 5055 on the server, publish another one, for example `"5056:5055"`, and enter that.

### Differences from Seerr

Accounts are arrd's own, with two roles: admins, and requesters whose requests wait for approval. Some things differ from Seerr:

- Movies and shows you monitor in arrd are listed as approved requests, even if nobody asked for them.
- Declining or deleting an approved request stops arrd from looking for the title. Files and running downloads are kept.
- Seasons and folders cannot be changed when approving from an app. Use arrd's Requests page to approve only some seasons.
- There are no quotas, issues, watchlists, notifications, Rotten Tomatoes ratings or separate 4K requests.

## Updating

| Image tag | What you get                           |
| --------- | -------------------------------------- |
| `:latest` | The newest release                     |
| `:1.2`    | Only fixes for that version            |
| `:edge`   | The current state of the `main` branch |

An update may upgrade the database, which older versions cannot undo. Back up the data folder first.

<details>
<summary>Update automatically with Watchtower</summary>

Add the label to the `arrd` service, and add [Watchtower](https://github.com/nicholas-fedor/watchtower) next to it:

```yaml
services:
  arrd:
    # ...as above, plus:
    labels:
      com.centurylinklabs.watchtower.enable: "true"

  watchtower:
    image: ghcr.io/nicholas-fedor/watchtower:latest
    environment:
      WATCHTOWER_LABEL_ENABLE: "true" # only update containers with the label
      WATCHTOWER_CLEANUP: "true"
      WATCHTOWER_POLL_INTERVAL: "3600"
      WATCHTOWER_TIMEOUT: 30s
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
    restart: unless-stopped
```

With rootless Docker, mount `$XDG_RUNTIME_DIR/docker.sock` as `/var/run/docker.sock` instead.

</details>

## Development

- `cmd/arrd`: the entry point. `internal/`: all application code. `web/`: the SvelteKit UI.
- The HTTP API is defined in `tools/openapi.yaml`. After changing it, or the SQL in `internal/store`, regenerate the code with `go generate ./tools` (Go) and `cd web && npm run gen:api` (TypeScript). Don't edit generated files by hand.
- Tests: `go test ./...` and `cd web && npm run check && npm test`.

## Disclaimer

arrd is provided as is, with no warranty. **You are solely responsible for how you configure and use it.** That includes:

- the indexers, trackers and content you choose to search and download, and following the copyright and other laws where you live;
- your VPN and network setup, including whether traffic actually goes through the tunnel;
- exposing the web UI beyond your own machine, and keeping your password, API key and other credentials safe;
- the folders arrd is given, including files it moves, renames or replaces during imports.

The authors are not liable for any damage, data loss, legal consequences or other harm arising from your configuration or use of this software.

## License

arrd is released under the [MIT License](LICENSE). Its dependencies keep their own licenses. Notably, the torrent engine (`github.com/anacrolix/torrent` and related modules) is MPL-2.0, and `github.com/Kcchouette/cardigann-go` is LGPL-3.0.
