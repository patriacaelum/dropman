# dropman

1dropman` is a desktop app that manages the lifecycle of one DigitalOcean GPU Droplet for Ollama + Open WebUI. The GPU droplet is billed at a higher rate, even when on standby, so it is created and destroyed to minimizez cost. The models and Open WebUI data stay on a volume for fast startup and to retain chat history.


## Usage

### Config

Settings live in Fyne app storage as `config.json`:

- **Windows**: `%LOCALAPPDATA%\fyne\com.dropman.app\config.json`
- **macOS**: `~/Library/Preferences/fyne/com.dropman.app/config.json` or Fyne's current storage root
- **Linux**: `~/.config/fyne/com.dropman.app/config.json`

The file is written with owner-only permissions where the OS supports that. It stores the DigitalOcean token and Open WebUI password.

If a token or password is already stored, Settings shows those fields as dots. Edit the field to replace the stored value.

Stories live beside that file in `stories/<id>.json`. Those files keep the story name, optional bubble icon, system prompt, character links, character folder, model, temperature, last draft path, and last expansion preview. Vault Markdown stays in the vault.

The window opens maximized. The left sidebar has a settings bubble, one bubble per story, and `+` to create a story. Startup restores the last selection. If none is stored, the settings bubble is selected.

### Stories

Click `+` and enter a name. An optional icon is shown on the bubble. If the icon is empty, the bubble uses the first two letters of the story name.

Click a story bubble to open its workspace: system prompt, character links, draft, Expand, and a preview. Story settings hold the model dropdown and temperature. Temperature defaults to `0.8`.

Linked character files are sent with the draft. If a character folder is set, every `.md` file under that folder is included too. Duplicate paths are sent once.

Right-click a story bubble to rename or delete it. Delete removes the story JSON only. Vault notes are kept.

Edits autosave to the story JSON. Switching stories also saves.

### Expand

Expand talks to Open WebUI over the Droplet HTTPS address using the Settings admin email and password. Ollama stays private on the Droplet.

The Droplet must be HTTPS-ready. Choose a model from the dropdown, which lists models already on Open WebUI. **Refresh** reloads that list. If the selected model is missing, Expand fails and does not pull a model.

Expand requires a draft Markdown file. Tokens stream into the preview. The result is written beside the draft as `draftname-expanded-YYYYMMDD-HHMMSS.md`. The draft file is never overwritten.

If a linked character file is missing, Expand asks whether to remove the link. Cancel leaves the story unchanged.

### DigitalOcean Token

1. Open [DigitalOcean API tokens](https://cloud.digitalocean.com/account/api/tokens).
2. Generate a personal access token. Full Access works. For custom scopes, grant:
   - `droplet:create`, `droplet:read`, `droplet:delete`
   - `block_storage:create`, `block_storage:read`
   - `sizes:read`, `regions:read`, `image:read`, `snapshot:read`, `actions:read`, `vpc:read`
   - `ssh_key:read` if Settings has an SSH fingerprint
3. Paste it into Settings. The token usually starts with `dop_v1_`. Hover the info icon beside a Settings field for required/optional notes, defaults, and what dropman fills in automatically.

Regions load automatically when Settings opens with a saved token, and again after the API token or size slug is edited and focus leaves the field.


### Defaults

| Setting      | Default              | Notes                                                                |
| ------------ | -------------------- | -------------------------------------------------------------------- |
| Droplet name | `fiction-writer`     |                                                                      |
| Size         | `gpu-4000adax1-20gb` |                                                                      |
| Image        | `gpu-h100x1-base`    | May be a slug or a snapshot ID. `dropman` does not create snapshots. |
| Volume Size  | `100` GB             |                                                                      |
| Idle Timeout | `60` minutes         |                                                                      |

Region is chosen from the DigitalOcean GPU catalog for the configured size, not from live `/v2/sizes` capacity. Settings loads those regions automatically. RTX 4000 Ada is currently offered in `tor1`. Create can still fail if that region has no free GPU at that moment.

### Create and Destroy

Droplet controls live on the settings bubble: status, IP, cost, Create, Destroy, Refresh, Open WebUI, the log, and Settings.

**Create** confirms size, region, and hourly price. The app finds or creates a volume named from the Droplet name, attaches it, and sends cloud-init.

**Status** becomes `Running` when the Droplet is active and has a public IP. **Open WebUI** stays disabled until `https://<ip>/` responds. The browser will warn about the self-signed Caddy certificate; accept it for this personal host.

**Destroy** asks for confirmation, deletes the Droplet, and leaves the volume. Delete the volume in DigitalOcean if you also want that storage billing to stop.

If more than one GPU Droplet has the configured name, the app refuses **Create** and **Destroy**.

### Cloud-init

Default user-data:

- Mounts the Volume at `/mnt/dropman` by `/dev/disk/by-id/scsi-0DO_Volume_<name>`
- Installs Docker if needed and starts Ollama + Open WebUI on localhost
- Puts models and Open WebUI data on the Volume
- Creates or resets the admin user from Settings email and password
- Serves HTTPS on port 443 by default with Caddy and a self-signed certificate
- Redirects HTTP on port 80 to HTTPS
- Serves `/dropman/heartbeat` over HTTPS with basic auth (`dropman` + the same password)
- Does not pull a model by default

Ollama (`11434`) and Open WebUI (`8080`) are not published on the public interface.

`user_data` is limited to 64 KiB. The rendered script contains the encoded admin password because the droplet needs it at boot.

Override the script in Settings if you know what you are changing. Keep the volume mount and HTTPS/heartbeat paths if you still want idle detection and the Open WebUI button.

### Idle Destroy

While this app is open, it polls the heartbeat every 15 seconds. Heartbeat requests do not count as use. After the idle timeout, a dialog appears 5 minutes before destroy. **Keep running** resets the timer. No keep, or **Destroy now**, deletes the droplet and keeps the volume.

Closing the app does not auto-destroy. A forgotten droplet keeps billing until you destroy it.

### Cost

The settings panel shows the size hourly rate and session cost from droplet `created_at`. Volume storage is extra and continues after destroy.


## Build

Requires Go, a C compiler, and CGO. Fyne does not build with `CGO_ENABLED=0`. Outputs go to `dist/linux/dropman`, `dist/windows/dropman.exe`, and `dist/macos/*.app`. Windows builds use `-ldflags "-H windowsgui"` so the exe opens without a console. macOS builds are `.app` bundles so Finder does not open Terminal.

### Windows

#### Native Windows
Windows native: install [Go](https://go.dev/dl/) and a GCC toolchain such as [WinLibs](https://winlibs.com/) or MSYS2 `mingw-w64-ucrt-x86_64-gcc`. Then:

```powershell
$env:CGO_ENABLED = "1"
go build -ldflags "-H windowsgui" -o dropman.exe
```

#### WSL

```bash
sudo apt install gcc pkg-config libgl1-mesa-dev xorg-dev libxxf86vm-dev libwayland-dev libxkbcommon-dev gcc-mingw-w64-x86-64
make linux
```

### macOS

```bash
make macos
```

Install Go and Xcode Command Line Tools, then `go build`. `make macos` also needs osxcross plus an Apple macOS SDK (`o64-clang` / `oa64-clang` on PATH). Apple SDK license applies.


### Linux

Install Go, `gcc`, and the Fyne OS packages for your distro (`libgl1-mesa-dev`, `xorg-dev`, `libwayland-dev`, `libxkbcommon-dev` on Debian/Ubuntu).

```bash
make linux
```

Publishing a GitHub Release builds and attaches `dropman-linux-amd64` and `dropman-windows-amd64.exe`.