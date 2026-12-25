<p align="center"><img src="web/static/favicon.svg" width="96" alt="FlowCloud logo"></p>

# FlowCloud

A self-hosted personal cloud for family and friends: files, sharing, document editing with OnlyOffice,
and search inside documents (with OCR).

Your files stay ordinary files in ordinary folders. The database only holds what surrounds them:
accounts, groups, shares, trash and the search index.

> Young project: it has not had a security audit yet. Keep backups.

## Requirements

- a Linux server with Docker and Docker Compose (in a Proxmox LXC container, enable "nesting");
- about 10 GB of free disk space for the images;
- memory: about 1 GB at rest in our tests, more in use (OCR, editing). Plan for 4 GB;
- for access from outside, a reverse proxy with HTTPS.

## Installation

```bash
git clone https://github.com/SkillFXX/flowcloud.git
```

Then, in the `flowcloud` folder:

```bash
./install.sh
```

The script asks for the files folder, the port and the services you want, then installs everything. Nothing is mandatory:
without any service, FlowCloud runs with just its database. The first build takes several minutes.

Open `http://server-address:8090` and **create the administrator account right away**: until it exists,
the first person to open the page becomes the administrator. Only expose the site to the Internet afterwards.

**Later on:** run `./install.sh` again to update, add or remove services, or change the port.

**Without the script:** copy `.env.example` to `.env`, fill it in, create the `DATA_DIR` folder owned by `PUID:PGID`, then run
`docker compose up -d --build`.

## Access from outside

Point the reverse proxy (HTTPS) to port 8090. It must forward `X-Forwarded-Proto` and `X-Forwarded-For`
(Nginx Proxy Manager does) and accept requests of at least 10 MB: files are uploaded in 8 MB chunks.
To draw together live, it must also allow WebSockets ("Websockets Support" in Nginx Proxy Manager);
without them, everyone draws alone.

## Services and features

Two places, two roles:

- **`./install.sh`** (the `.env` file): what is **installed** on the server;
- **Administration**, in the web interface: what is **turned on**, and every setting.

| Feature | To install |
|---|---|
| Document editing and document thumbnails | OnlyOffice |
| Search inside documents, OCR | Tika |
| Artificial intelligence | Ollama, or nothing with a remote service (Gemini, ChatGPT, OpenAI-compatible) |
| Drawings, WebDAV, email, bot check | nothing |

A feature whose service is missing is hidden from everyone. Turning a feature off deletes nothing, but does not stop
its service: to free its memory, remove it with `./install.sh`. The service's data is kept.

**Bot check (Cloudflare Turnstile):** site key and secret key from the Cloudflare dashboard. If Cloudflare is unreachable,
nobody can sign in: set `FLOWCLOUD_TURNSTILE=off` in `.env` and run `docker compose up -d`.

**Artificial intelligence:** the module summarizes a file (file menu → "Summarize"), using the file's text or the text
extracted by Tika. The administrator chooses the provider (Ollama, Google Gemini, OpenAI or any OpenAI-compatible
service), the address, the API key and the model. For a local AI, install Ollama with `./install.sh`, which also offers
the models. With a remote service, the content of the summarized files is sent to it.

**Search by meaning** (optional, in the AI module): finds a document by its subject, without its exact words. It needs
search inside documents and an embedding model: `bge-m3` for Ollama
(`docker compose exec ollama ollama pull bge-m3`), `gemini-embedding-001` for Gemini, `text-embedding-3-small` for OpenAI.
The text of **all** documents is sent to the chosen service: with a remote one, it leaves your server.

**Email notifications:** the administrator enters an SMTP server, a sender and the site address, then sends themselves a
test. Everyone is then told about what is shared with them and about changes in shared files (grouped together), and
chooses what to receive in Settings → Preferences.

**Document thumbnails:** with OnlyOffice, text documents, spreadsheets and presentations get a preview of their first page.
Previews are prepared in the background, one at a time.

## Trash and previous versions

The trash empties itself after 30 days. A file replaced or edited in FlowCloud keeps its previous versions for 30 days
(at most 20 per file): file menu → Details → Versions. Both durations are set in Administration → Storage. Versions
count towards the quota, but the oldest ones are deleted automatically when space runs out. A change made directly
on the disk does not create a version.

## Installing the app

FlowCloud can be installed as an app, on computers and phones. HTTPS is required.

- Edge, Chrome: Settings → Preferences → "Install FlowCloud", or the browser menu.
- iPhone, iPad: in Safari, Share → "Add to Home Screen".

Files stay online: they cannot be opened without a connection.

## WebDAV

Off by default. Once turned on (Administration → Sign-in and access), everyone can mount their files on their computer or
phone at `https://your-domain/dav/` (or `http://server-address:8090/dav/`):

- username: the account's email address; password: the account's password;
- the root is "My files", plus a **Shared with me** folder (files and folders shared by others, read-only or editable
  depending on the share). Its name follows the account's language (`webdav.shared_folder` in the translations);
- deleting moves to the trash, the quota applies, and history and shares follow just like on the site;
- Windows ("Map network drive") only accepts plain-text passwords over HTTPS, unless the registry is changed;
  macOS (Finder → Connect to Server), Nextcloud, rclone, Cyberduck and mobile clients should work.

Behind a reverse proxy, allow the `PROPFIND`, `MKCOL`, `MOVE`, `COPY`, `LOCK`... methods and do not limit the upload
size (nginx: `client_max_body_size 0;` and `proxy_request_buffering off;`).

## OnlyOffice (document editing)

Install it with `./install.sh`, then save its address **as seen by the browser** in Administration → Documents:

- on the local network, `http://server-address:8091`;
- from the Internet, it needs its own domain name over HTTPS (for example `office.example.com`), which the reverse proxy
  sends to port 8091, with WebSocket support. A FlowCloud on HTTPS cannot open an OnlyOffice on HTTP.

FlowCloud and OnlyOffice talk over Docker's internal network: there is nothing else to configure.
Its first start takes a minute or two.

**Using an existing OnlyOffice:** do not install it with the script. In `.env`, set its secret
(`ONLYOFFICE_JWT_SECRET`) and the address it can use to reach FlowCloud (`FLOWCLOUD_PUBLIC_URL`), run
`docker compose up -d`, then save its address in the administration.

## Background processing

Background jobs wait their turn in the database: a restart loses nothing. Everything is set in
**Administration → Search**: reading documents, OCR and its languages. The queue is shown there too.

## Backup

You need **both** the data folder and the database. Without the database, the files are intact
but accounts and shares are lost.

```bash
docker compose exec -T db pg_dump -U flowcloud -Fc flowcloud > flowcloud.dump
```

Then copy `flowcloud.dump`, `.env` and the `DATA_DIR` folder somewhere other than this server.
For a perfectly consistent copy, stop FlowCloud during the backup
(`docker compose stop app`, then `docker compose start app`).

## Restore

Put `.env` and the data folder back, then, in this order:

```bash
docker compose up -d --wait db
```

```bash
docker compose exec -T db pg_restore -U flowcloud -d flowcloud --clean --if-exists < flowcloud.dump
```

```bash
docker compose up -d --build
```

## Updating

When a newer version is published, the administrator is told at the bottom of the sidebar
(can be turned off in Administration → Updates). On the server, in the FlowCloud folder:

```bash
./install.sh update
```

The script backs up the database (in `backups/`, the last three are kept), fetches the code with git, saves open
documents, rebuilds and restarts. The database and the files are kept; the database upgrades itself on startup.
To go back, restore the backup with the previous version. `./update.sh` does the same thing.

**From a version with the photo library:** FlowCloud no longer handles photos separately (tools such as
[Immich](https://immich.app) do it better). On first start, "My photos" becomes the `Photos` folder of "My files", and
galleries become subfolders of it, shared with the same people. Albums are not carried over. If an account could not be
migrated, its photos stay in `photos/` (data folder), the reason is in the logs, and FlowCloud tries again at every start.

The notice and the script assume an installation made with `git clone`. If you used a copy of the archive,
replace the folder with a clone and put the `.env` file back in it.

## Troubleshooting

```bash
docker compose logs --tail 100 app
```

- "permission denied" on startup: the data folder does not belong to `PUID:PGID`.
- Search does not find a document: OnlyOffice only saves a few seconds after the document is closed; a file placed
  on the disk by hand is detected within 10 minutes.
- A search result does not open the PDF at the right page: it was analyzed by an older version. In
  Administration → Search, "Re-analyze all documents".
- No thumbnails for office documents: check in the logs that OnlyOffice accepts the secret (error -8: different secret).

## Languages

The interface is available in French and English, and partially in German, Spanish and Chinese. Adding or fixing a language
only takes a simple JSON file, no programming: see [CONTRIBUTING.md](CONTRIBUTING.md). Error messages sent by the server
are still in French.

## Development

`make db`, `make run` (http://localhost:8090) and `make test` use `compose.dev.yaml`.
