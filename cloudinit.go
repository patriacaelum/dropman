package main

import (
	"encoding/base64"
	"fmt"
	"strings"
)

const userDataMaxBytes = 64 * 1024

const defaultUserDataTemplate = `#!/bin/bash
set -euxo pipefail
exec > >(tee -a /var/log/dropman-init.log) 2>&1

VOLUME_NAME="{{VOLUME_NAME}}"
MOUNT_POINT="/mnt/dropman"
ADMIN_EMAIL="$(printf '%s' '{{ADMIN_EMAIL_B64}}' | base64 -d)"
ADMIN_PASSWORD="$(printf '%s' '{{ADMIN_PASSWORD_B64}}' | base64 -d)"
HEARTBEAT_USER="{{HEARTBEAT_USER}}"

retry() {
  local n=0
  until "$@"; do
    n=$((n+1))
    if [ "$n" -ge 60 ]; then
      echo "retry failed: $*"
      return 1
    fi
    sleep 2
  done
}

mount_volume() {
  local dev="/dev/disk/by-id/scsi-0DO_Volume_${VOLUME_NAME}"
  retry test -e "$dev"
  if [ -e "${dev}-part1" ]; then
    dev="${dev}-part1"
  fi
  mkdir -p "$MOUNT_POINT"
  if ! findmnt -n "$MOUNT_POINT" >/dev/null 2>&1; then
    mount -o defaults,discard,noatime "$dev" "$MOUNT_POINT"
  fi
  if ! grep -q "$MOUNT_POINT" /etc/fstab; then
    echo "$dev $MOUNT_POINT ext4 defaults,nofail,discard,noatime 0 2" >> /etc/fstab
  fi
}

install_docker() {
  if ! command -v docker >/dev/null 2>&1; then
    curl -fsSL https://get.docker.com | sh
  fi
  if command -v nvidia-ctk >/dev/null 2>&1; then
    nvidia-ctk runtime configure --runtime=docker || true
  fi
  systemctl enable --now docker
  systemctl restart docker
}

install_caddy() {
  if command -v caddy >/dev/null 2>&1; then
    return 0
  fi
  apt-get update
  apt-get install -y debian-keyring debian-archive-keyring apt-transport-https curl gnupg
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | tee /etc/apt/sources.list.d/caddy-stable.list
  apt-get update
  apt-get install -y caddy
}

public_ip() {
  curl -fsS http://169.254.169.254/metadata/v1/interfaces/public/0/ipv4/address
}

write_heartbeat() {
  mkdir -p "$MOUNT_POINT/caddy" "$MOUNT_POINT/heartbeat"
  cat > "$MOUNT_POINT/heartbeat/server.py" <<'PY'
#!/usr/bin/env python3
import json
import time
from http.server import BaseHTTPRequestHandler, HTTPServer

LOG = "/mnt/dropman/caddy/access.log"
BOOT = time.time()

def last_activity():
    last = BOOT
    try:
        with open(LOG, "r", encoding="utf-8", errors="ignore") as fh:
            for line in fh:
                line = line.strip()
                if not line:
                    continue
                try:
                    event = json.loads(line)
                except Exception:
                    continue
                req = event.get("request") or {}
                uri = req.get("uri") or ""
                if uri.startswith("/dropman/heartbeat"):
                    continue
                ts = event.get("ts")
                if isinstance(ts, (int, float)) and ts > last:
                    last = float(ts)
    except FileNotFoundError:
        pass
    return last

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        body = json.dumps({"last_activity": last_activity(), "ok": True}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        return

HTTPServer(("127.0.0.1", 9100), Handler).serve_forever()
PY
  chmod 755 "$MOUNT_POINT/heartbeat/server.py"
  cat > /etc/systemd/system/dropman-heartbeat.service <<EOF
[Unit]
Description=dropman Open WebUI heartbeat
After=network.target

[Service]
ExecStart=/usr/bin/python3 $MOUNT_POINT/heartbeat/server.py
Restart=always

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable --now dropman-heartbeat
}

write_caddy() {
  local ip hash
  ip="$(public_ip)"
  mkdir -p "$MOUNT_POINT/caddy"
  if [ ! -f "$MOUNT_POINT/caddy/cert.pem" ]; then
    openssl req -x509 -newkey rsa:2048 -nodes \
      -keyout "$MOUNT_POINT/caddy/key.pem" \
      -out "$MOUNT_POINT/caddy/cert.pem" \
      -days 825 -subj "/CN=${ip}"
  fi
  hash="$(caddy hash-password --plaintext "$ADMIN_PASSWORD")"
  cat > /etc/caddy/Caddyfile <<EOF
{
  auto_https off
}

:80 {
  redir https://{host}{uri} permanent
}

:443 {
  tls $MOUNT_POINT/caddy/cert.pem $MOUNT_POINT/caddy/key.pem
  log {
    output file $MOUNT_POINT/caddy/access.log
  }
  handle /dropman/heartbeat {
    basicauth {
      ${HEARTBEAT_USER} ${hash}
    }
    reverse_proxy 127.0.0.1:9100
  }
  handle {
    reverse_proxy 127.0.0.1:8080
  }
}
EOF
  systemctl enable --now caddy
  systemctl reload caddy || systemctl restart caddy
}

start_stack() {
  local ip secret
  ip="$(public_ip)"
  mkdir -p "$MOUNT_POINT/ollama" "$MOUNT_POINT/open-webui"
  if [ ! -f "$MOUNT_POINT/open-webui/secret_key" ]; then
    openssl rand -hex 32 > "$MOUNT_POINT/open-webui/secret_key"
  fi
  secret="$(cat "$MOUNT_POINT/open-webui/secret_key")"
  docker network create dropman >/dev/null 2>&1 || true
  docker rm -f ollama open-webui >/dev/null 2>&1 || true
  docker pull ollama/ollama
  docker pull ghcr.io/open-webui/open-webui:cuda
  docker run -d --name ollama --restart always --gpus=all \
    --network dropman \
    -v "$MOUNT_POINT/ollama:/root/.ollama" \
    ollama/ollama
  docker run -d --name open-webui --restart always \
    --network dropman \
    -p 127.0.0.1:8080:8080 \
    -v "$MOUNT_POINT/open-webui:/app/backend/data" \
    -e OLLAMA_BASE_URL=http://ollama:11434 \
    -e WEBUI_AUTH=True \
    -e ENABLE_SIGNUP=False \
    -e WEBUI_ADMIN_EMAIL="$ADMIN_EMAIL" \
    -e WEBUI_ADMIN_PASSWORD="$ADMIN_PASSWORD" \
    -e WEBUI_SECRET_KEY="$secret" \
    -e WEBUI_URL="https://${ip}" \
    ghcr.io/open-webui/open-webui:cuda
}

reset_admin_password() {
  retry docker exec open-webui test -f /app/backend/data/webui.db
  cat > "$MOUNT_POINT/heartbeat/reset_pw.py" <<'PY'
import bcrypt, os, sqlite3
email = os.environ["EMAIL"].strip().lower()
password = os.environ["PASS"]
hashed = bcrypt.hashpw(password.encode(), bcrypt.gensalt(rounds=12)).decode()
con = sqlite3.connect("/app/backend/data/webui.db")
tables = {row[0] for row in con.execute("SELECT name FROM sqlite_master WHERE type='table'")}
if "auth" in tables:
    cur = con.execute("UPDATE auth SET password=? WHERE email=?", (hashed, email))
else:
    cur = con.execute("UPDATE user SET password_hash=? WHERE email=?", (hashed, email))
con.commit()
print("password rows updated:", cur.rowcount)
PY
  docker cp "$MOUNT_POINT/heartbeat/reset_pw.py" open-webui:/tmp/reset_pw.py
  docker exec -e EMAIL="$ADMIN_EMAIL" -e PASS="$ADMIN_PASSWORD" open-webui python3 /tmp/reset_pw.py
}

lock_firewall() {
  apt-get update
  apt-get install -y ufw
  ufw allow OpenSSH
  ufw allow 80/tcp
  ufw allow 443/tcp
  ufw --force enable
}

mount_volume
mkdir -p "$MOUNT_POINT/ollama" "$MOUNT_POINT/open-webui" "$MOUNT_POINT/caddy"
install_docker
install_caddy
write_heartbeat
start_stack
reset_admin_password
write_caddy
lock_firewall
`

type userDataVars struct {
	VolumeName    string
	AdminEmail    string
	AdminPassword string
}

func DefaultUserDataTemplate() string {
	return defaultUserDataTemplate
}

func RenderUserData(template string, cfg Config, volumeName string) (string, error) {
	if strings.TrimSpace(template) == "" {
		template = defaultUserDataTemplate
	}
	out := template
	repl := map[string]string{
		"{{VOLUME_NAME}}":        volumeName,
		"{{ADMIN_EMAIL_B64}}":    base64.StdEncoding.EncodeToString([]byte(cfg.AdminEmail)),
		"{{ADMIN_PASSWORD_B64}}": base64.StdEncoding.EncodeToString([]byte(cfg.AdminPassword)),
		"{{HEARTBEAT_USER}}":     heartbeatUser,
	}
	for k, v := range repl {
		out = strings.ReplaceAll(out, k, v)
	}
	if len(out) > userDataMaxBytes {
		return "", fmt.Errorf("user data is %d bytes; DigitalOcean limit is %d", len(out), userDataMaxBytes)
	}
	return out, nil
}
