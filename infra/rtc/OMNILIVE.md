# Zevolive / zevolive.com — deploy calling (TURN + SFU) then identity

Droplet public IP: `139.59.72.116`

DNS (all A → that IP) — **`api.` is required**:

- `api.zevolive.com`
- `admin.zevolive.com`
- `db.zevolive.com`
- `sfu.zevolive.com`
- `turn.zevolive.com`

> Migrating from `omnilive.online`: add the A records above (especially
> **`api.zevolive.com`** — the apex `zevolive.com` alone is not enough), then
> run the checklist below. Nginx / RTC / `update-server.sh` rewrite the old
> hostnames automatically.

## One-time on the droplet (or domain migration)

```bash
cd /root/Xani   # or wherever the git checkout lives
git fetch origin
git checkout zevolive
git pull --ff-only origin zevolive

# 0) Postgres 16 + Go + identity :8081 + pgweb :5050  (skip if already up)
sudo bash backend-services/dev/deploy-server.sh

# 1) nginx api + db (creates OR migrates omnilive.online → zevolive.com); then TLS
sudo bash backend-services/dev/install-omnilive.sh
sudo python3 -m certbot --nginx -d api.zevolive.com -d db.zevolive.com

# 2) admin dashboard (rewrites the admin site to the new host + cert)
sudo DOMAIN=admin.zevolive.com VITE_APP_NAME=Zevolive \
  bash client-apps/admin-web/install-admin.sh

# 3) Media plane (coturn + LiveKit + nginx for wss://sfu.zevolive.com)
#    Re-run refreshes hosts in /opt/xani/rtc/.env; secrets are kept.
sudo RTC_PUBLIC_IP=139.59.72.116 \
  RTC_TURN_HOST=turn.zevolive.com RTC_SFU_HOST=sfu.zevolive.com \
  bash infra/rtc/deploy.sh

# 4) Identity picks up RTC secrets + admin rebuild
sudo bash backend-services/dev/update-server.sh
```

## Verify

```bash
docker ps | grep xani-
curl -fsS https://sfu.zevolive.com/
curl -fsS https://api.zevolive.com/healthz
journalctl -u xani-identity -n 40 --no-pager
```

## App clients

`zevolive` carries Android + iOS + admin-web (full MaxLive clone, rebranded).

- Package / bundle: `com.zevolivetech.android` (must match live Play Store for updates)
- API: `https://api.zevolive.com`
- Deep links: `zevolive.com`
- Release: `cd client-apps && .\release.bat 1.0.0`
- Debug: `cd client-apps && .\android.bat`

Create Google OAuth clients for `com.zevolivetech.android` before enabling Sign-In — do not reuse MaxLive ids. After a domain change, rebuild the app so `API_BASE_URL` / `DEEP_LINK_HOST` ship the new host.

## Media (DigitalOcean Spaces)

| Setting | Value |
|---------|--------|
| Bucket | `wavetechnologies` |
| Region | `sgp1` |
| Prefix | `zevolive/` |
| Origin | `https://wavetechnologies.sgp1.digitaloceanspaces.com` |
| Public CDN base | `https://wavetechnologies.sgp1.cdn.digitaloceanspaces.com/zevolive` |

`update-server.sh` / first-boot `deploy-server.sh` write these into `/opt/xani/backend-services/dev/.env`. Enable **CDN** on the Space in the DO console if the CDN host 404s. File listing of the bucket confirms the `zevolive/` folder exists.
