# Zevolive / omnilive.online — deploy calling (TURN + SFU) then identity

Droplet public IP: `139.59.72.116`

DNS (all A → that IP):

- `api.omnilive.online`
- `admin.omnilive.online`
- `db.omnilive.online`
- `sfu.omnilive.online`
- `turn.omnilive.online`

## One-time on the droplet

```bash
cd /root/Xani   # or wherever the git checkout lives
git fetch origin
git checkout zevolive
git pull --ff-only origin zevolive

# 0) Postgres 16 + Go + identity :8081 + pgweb :5050
sudo bash backend-services/dev/deploy-server.sh

# 1) nginx api + db (HTTP); then TLS
sudo bash backend-services/dev/install-omnilive.sh
sudo python3 -m certbot --nginx -d api.omnilive.online -d db.omnilive.online

# 2) admin dashboard
sudo DOMAIN=admin.omnilive.online VITE_APP_NAME=Zevolive \
  bash client-apps/admin-web/install-admin.sh

# 3) Media plane (coturn + LiveKit + nginx for wss://sfu.omnilive.online)
sudo RTC_PUBLIC_IP=139.59.72.116 \
  RTC_TURN_HOST=turn.omnilive.online RTC_SFU_HOST=sfu.omnilive.online \
  bash infra/rtc/deploy.sh

# 4) Identity picks up RTC secrets + admin rebuild
sudo bash backend-services/dev/update-server.sh
```

## Verify

```bash
docker ps | grep xani-
curl -fsS https://sfu.omnilive.online/
curl -fsS https://api.omnilive.online/healthz
journalctl -u xani-identity -n 40 --no-pager
```

## App clients

`zevolive` carries Android + iOS + admin-web (full MaxLive clone, rebranded).

- Package / bundle: `com.zevolivetech.android` (must match live Play Store for updates)
- API: `https://api.omnilive.online`
- Release: `cd client-apps && .\release.bat 1.0.0`
- Debug: `cd client-apps && .\android.bat`

Create Google OAuth clients for `com.zevolivetech.android` before enabling Sign-In — do not reuse MaxLive ids.

## Media (DigitalOcean Spaces)

| Setting | Value |
|---------|--------|
| Bucket | `wavetechnologies` |
| Region | `sgp1` |
| Prefix | `zevolive/` |
| Origin | `https://wavetechnologies.sgp1.digitaloceanspaces.com` |
| Public CDN base | `https://wavetechnologies.sgp1.cdn.digitaloceanspaces.com/zevolive` |

`update-server.sh` / first-boot `deploy-server.sh` write these into `/opt/xani/backend-services/dev/.env`. Enable **CDN** on the Space in the DO console if the CDN host 404s. File listing of the bucket confirms the `zevolive/` folder exists.
