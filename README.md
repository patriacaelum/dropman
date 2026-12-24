# dropman

Desktop app that creates and destroys one DigitalOcean GPU Droplet for Ollama + Open WebUI. Destroy stops GPU billing. Models and Open WebUI data stay on a Volume.

## Build

Need Go (latest stable), a C compiler, and CGO. Fyne does not build with `CGO_ENABLED=0`.

Windows: install [Go](https://go.dev/dl/) and a GCC toolchain such as [WinLibs](https://winlibs.com/) or MSYS2 `mingw-w64-ucrt-x86_64-gcc`. Then:

```powershell
$env:CGO_ENABLED = "1"
go build -o dropman.exe
```

macOS: install Go and Xcode Command Line Tools, then `go build`.

Linux: install Go, `gcc`, and the Fyne OS packages for your distro (`libgl1-mesa-dev`, `xorg-dev` on Debian/Ubuntu). Then `go build`.

Run the binary. First launch has no token; open Settings.

## Config

Settings live in Fyne app storage as `config.json`:

- Windows: `%LOCALAPPDATA%\fyne\com.dropman.app\config.json`
- macOS: `~/Library/Preferences/fyne/com.dropman.app/config.json` or Fyne's current storage root
- Linux: `~/.config/fyne/com.dropman.app/config.json`

The file is written with owner-only permissions where the OS supports that. It stores the DigitalOcean token and Open WebUI password. Do not commit it.

After save, Settings does not re-display the token or password. Leave those fields blank to keep the stored values.

## DigitalOcean token

1. Open [DigitalOcean API tokens](https://cloud.digitalocean.com/account/api/tokens).
2. Generate a personal access token with write scope.
3. Paste it into Settings. The token starts with `dop_v1_`.

The app needs droplet, volume, and size access. A full-access personal token is enough for personal use.

## Defaults

| Setting | Default |
| --- | --- |
| Droplet name | `fiction-writer` |
| Size | `gpu-4000adax1-20gb` |
| Image | `gpu-h100x1-base` |
| Volume size | `100` GB |
| Idle timeout | `60` minutes |

Region is chosen from `GET /v2/sizes` for the configured size. RTX 4000 Ada is currently offered in `tor1`.

Image may be a slug or a snapshot ID. The app does not create snapshots.

## Create and destroy

Create confirms size, region, and hourly price. The app finds or creates a Volume named from the Droplet name, attaches it, and sends cloud-init.

Status becomes `Running` when the Droplet is active and has a public IP. **Open WebUI** stays disabled until `https://<ip>/` responds. The browser will warn about the self-signed Caddy certificate; accept it for this personal host.

Destroy asks for confirmation, deletes the Droplet, and leaves the Volume. Delete the Volume in DigitalOcean if you also want that storage billing to stop.

If more than one GPU Droplet has the configured name, the app refuses Create and Destroy.

## Cloud-init

Default user-data:

- Mounts the Volume at `/mnt/dropman` by `/dev/disk/by-id/scsi-0DO_Volume_<name>`
- Installs Docker if needed and starts Ollama + Open WebUI on localhost
- Puts models and Open WebUI data on the Volume
- Creates or resets the admin user from Settings email and password
- Terminates HTTPS on port 443 with Caddy
- Serves `/dropman/heartbeat` with HTTP basic auth (`dropman` + the same password)
- Does not pull a model

Ollama (`11434`) and Open WebUI (`8080`) are not published on the public interface.

`user_data` is limited to 64 KiB. The rendered script contains the encoded admin password because the Droplet needs it at boot.

Override the script in Settings if you know what you are changing. Keep the volume mount and HTTPS/heartbeat paths if you still want idle detection and the Open WebUI button.

## Idle destroy

While this app is open, it polls the heartbeat every 15 seconds. Heartbeat requests do not count as use. After the idle timeout, a dialog appears 5 minutes before destroy. **Keep running** resets the timer. No keep, or **Destroy now**, deletes the Droplet and keeps the Volume.

Closing the app does not auto-destroy. A forgotten Droplet keeps billing until you Destroy it.

## Cost

The main window shows the size hourly rate and session cost from Droplet `created_at`. Volume storage is extra and continues after Destroy.
