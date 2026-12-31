# FileBrowser Ark

> [!NOTE]
> **Personal Project Notice:** FileBrowser Ark is a personal fork created to replace the archived upstream [File Browser](https://github.com/filebrowser/filebrowser) on my own server. You are welcome to use, fork, or adapt it under the Apache 2.0 license, however **issues, support questions, and feature requests will not be answered unless they directly affect the main repository owner's setup.**

A hardened, Jellyfin-themed continuation of File Browser engineered for modern self-hosted Linux / Docker Swarm servers — adding native archive extraction, split-screen dual-pane browsing, folder tabs, a live bottom-right transfer manager with RAM-safe concurrency limits, and a real-time drive & memory dashboard.

---

## Screenshots & UI Preview

### Jellyfin-Inspired Login Screen
![Jellyfin-themed Login Screen](docs/screenshots/login.png)

### Folder Tabs, Split-Screen Dual-Pane & Archive Selection
![Dual-Pane and Folder Tabs](docs/screenshots/dual-pane.png)

### Archive Extraction Modal (`.zip`, `.rar`, `.7z`, `.tar*`, `.gz`, `.bz2`, `.xz`, `.zst`)
![Extract Archive Modal](docs/screenshots/extract-modal.png)

### Bottom-Right Transfer Manager (Live Speed, Paths, Concurrency Control)
![Bottom-Right Transfer Manager](docs/screenshots/transfer-manager.png)

### Storage & System Resources Dashboard (Drives + Live Server RAM)
![Storage and System Resources Dashboard](docs/screenshots/storage.png)

### One-Click Light Mode & Mobile Browser Support
![Light Mode](docs/screenshots/light-mode.png)
![Mobile Browser View](docs/screenshots/mobile-dark.png)

---

## How FileBrowser Ark Advances Beyond Original File Browser

Upstream File Browser was archived in 2026 and left several usability gaps and security concerns unaddressed. FileBrowser Ark builds directly on top of the codebase while remaining **100% database-compatible** with existing `filebrowser.db` installations:

| Area | Original File Browser (Archived) | FileBrowser Ark |
| :--- | :--- | :--- |
| **Archive Extraction** | Download-only archiving; no server-side extraction | Native extraction for `.zip`, `.rar`, `.7z`, `.tar*`, `.gz`, `.bz2`, `.xz`, `.zst` into a subfolder or custom directory, with Zip-Slip, symlink, and decompression-bomb limits |
| **Multi-Folder Workflow** | Single folder view at a time | **Folder Tabs** bar + **Split-Screen Dual-Pane** toggle with one-click **Move Here / Copy Here** between panes |
| **Transfer Visibility** | Minimal upload-only bar; copies/moves had no queue UI | Floating bottom-right **Transfer Manager** tracking uploads, copies, moves, and extractions with live speed, ETA/elapsed time, source → destination directory, and cancel/clear controls |
| **RAM / Concurrency Control** | Hardcoded 5 concurrent uploads | User-configurable **Max Concurrent Transfers (`1–10`, default `1`)** in Profile Settings to prevent RAM spikes on heavy transfers |
| **Storage & Resource View** | Single-folder disk bar in sidebar | Dedicated **Storage** dashboard listing all mounted drives (free/used/total space, filesystem type) + live server RAM usage (admin-scoped to avoid leaking host mount layout) |
| **Theme & Mobile UI** | Basic light/dark box UI; no quick theme switcher | Redesigned **Jellyfin-inspired dark theme** (`#101010` obsidian surfaces, `#AA5CC3` → `#00A4DC` gradients) with a **1-click Dark/Light toggle** in the header & sidebar (persisted per device) and responsive touch-friendly **mobile browser support** for tabs, dual-pane, storage, and transfers |
| **Public-Domain Security** | No login rate limiting; minimal HTTP headers; non-`Secure` JS auth cookie | IP-based **brute-force rate limiting & 15-minute lockout** on login, signup, and share passwords (reverse-proxy aware); hardened CSP, HSTS, `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`; HTTPS `Secure` auth cookies |
| **Deployment** | Manual binary packaging for Docker | Multi-stage `Dockerfile.build`, **Docker Swarm** `docker-stack.yml` (`stop-first` BoltDB-safe updates), and automated multi-arch (`amd64`/`arm64`) **GHCR** builds |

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

1. Back up `/path/to/your/database/filebrowser.db`.
2. Point your stack or `compose.yaml` volumes (`/srv`, `/database`, `/config`) at your existing host directories.
3. Replace the container with `ghcr.io/xekulx/filebrowser-ark:latest` (or build from `Dockerfile.build`).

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
