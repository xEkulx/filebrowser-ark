# FileBrowser Ark

A hardened, Jellyfin-themed fork of [File Browser](https://github.com/filebrowser/filebrowser) built as a drop-in replacement for the archived upstream project — with native archive extraction, split-screen dual-pane browsing, folder tabs, a live bottom-right transfer manager, and a server storage/RAM dashboard.

## What's New in FileBrowser Ark

- **Archive Extraction (`.zip`, `.rar`, `.7z`, `.tar*`, `.gz`, `.bz2`, `.xz`, `.zst`)** — Right-click or select any archive and choose **Extract Archive** (extract into a subfolder or custom destination) with built-in Zip-Slip, symlink, and decompression-bomb protection.
- **Folder Tabs & Split-Screen Dual-Pane** — Open multiple folders in tabs and toggle **Dual Pane** side-by-side (e.g. `Downloads` on the left, destination folder on the right) with one-click **Move Here / Copy Here** between panes.
- **Bottom-Right Transfer Manager** — Track active, queued, and completed uploads, copies, moves, and extractions with real-time speed, ETA/elapsed time, source → destination paths, and cancel/clear controls.
- **Configurable Concurrent Transfers** — Control how many transfers run simultaneously (`1–10`, default `1`) in **Profile Settings** to keep server RAM usage predictable.
- **Storage & Resource Space View** — View all mounted drives (free/used/total space, filesystem type) and live server RAM usage from the **Storage** sidebar page (admin-scoped so host mounts are never exposed to non-admin users).
- **Jellyfin-Inspired Theme** — Deep obsidian dark UI with Jellyfin purple-to-cyan (`#AA5CC3` → `#00A4DC`) accents, glassmorphic header, and rounded cards (Dark and Light themes remain selectable).
- **Security Hardening** — Built-in login & share-password brute-force rate limiting (5 failures → 15-minute IP lockout, reverse-proxy aware), hardened HTTP security headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`, HSTS, strict CSP), and HTTPS `Secure` auth cookies.

---

## Quick Start

### Option A: Docker Swarm (`docker stack deploy`)

Pushing this repo to GitHub automatically builds and publishes a multi-arch image (`linux/amd64` + `linux/arm64`) to GitHub Container Registry via [docker-publish.yml](.github/workflows/docker-publish.yml):

```text
ghcr.io/xekulx/filebrowser-ark:latest
```

To replace your old archived `filebrowser/filebrowser` service in an existing Swarm stack **without losing any data**:

1. **Back up** your existing database first:
   ```bash
   cp /path/to/your/database/filebrowser.db /path/to/your/database/filebrowser.db.bak
   ```
2. **Swap the image** in your stack file (or use [docker-stack.yml](docker-stack.yml)) from `filebrowser/filebrowser:latest` to:
   ```yaml
   image: ghcr.io/xekulx/filebrowser-ark:latest
   ```
3. Ensure your stack service keeps:
   - `replicas: 1` and `update_config.order: stop-first` (so the old container releases the `filebrowser.db` BoltDB lock cleanly before the new container starts).
   - Your existing `/srv`, `/database`, and `/config` volume mounts untouched.
4. **Redeploy the stack**:
   ```bash
   docker stack deploy -c docker-stack.yml filebrowser
   ```

> **Note for private GitHub repos:** Make the GHCR package public under GitHub → Packages → Package settings, or run `docker login ghcr.io` on your Swarm manager and deploy with `docker stack deploy --with-registry-auth -c docker-stack.yml filebrowser`.

### Option B: Docker Compose (Single Host)

```bash
git clone https://github.com/xEkulx/filebrowser-ark.git
cd filebrowser-ark
docker compose up -d --build
```

By default, [compose.yaml](compose.yaml) binds to `127.0.0.1:8080` so you can safely put it behind Nginx, Caddy, or Traefik.

---

## Migrating from Archived `filebrowser/filebrowser` (Zero Data Loss)

FileBrowser Ark is **100% database- and config-compatible** with upstream File Browser (`filebrowser.db` and `settings.json`). All existing users, passwords, scopes, rules, and shares carry over automatically.

### 1. Back up your existing database (recommended)

```bash
cp /path/to/your/database/filebrowser.db /path/to/your/database/filebrowser.db.bak
```

### 2. Clone FileBrowser Ark on your server

```bash
git clone https://github.com/xEkulx/filebrowser-ark.git
cd filebrowser-ark
```

### 3. Point `compose.yaml` at your existing volumes

Edit [compose.yaml](compose.yaml) and update the `volumes:` paths (and `UID`/`GID` if needed) to match your old FileBrowser container:

```yaml
    volumes:
      - /path/to/your/files:/srv
      - /path/to/your/database:/database
      - /path/to/your/config:/config
```

### 4. Stop the old container and start FileBrowser Ark

```bash
docker stop <old-filebrowser-container-name>
docker compose up -d --build
```

Your existing login, users, permissions, and files will be intact immediately — with the new Jellyfin UI, archive extraction, dual-pane view, transfer manager, and storage dashboard enabled.

---

## Hosting Securely on a Public Domain

When exposing FileBrowser Ark behind a reverse proxy (Nginx, Caddy, or Traefik):

1. **Always terminate TLS (HTTPS)** at your reverse proxy and forward `X-Forwarded-Proto: https` and `X-Forwarded-For` (overwriting any client-supplied header) so HSTS and IP-based login rate limiting work accurately.
2. **Keep shell execution disabled** (`EnableExec: false`, the default) and keep `FollowExternalSymlinks: false`.
3. **Disable self-signup** unless explicitly required, and consider placing **Authelia**, **Authentik**, or **Cloudflare Access** in front of your domain for an extra authentication layer.

### Example Caddyfile

```caddy
files.yourdomain.com {
    reverse_proxy 127.0.0.1:8080
}
```

### Example Nginx snippet

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    client_max_body_size 0;
}
```

---

## Building From Source (Without Docker)

Requires **Node.js 24+** (`pnpm`) and **Go 1.25+**:

```bash
cd frontend && pnpm install && pnpm run build
cd ..
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o filebrowser .
```

## License

[Apache License 2.0](LICENSE) © File Browser Contributors & FileBrowser Ark
