# Smilee production — deploy calling (TURN + SFU) then identity

## One-time on the droplet (`root@wavelivetesting`)

```bash
cd /root/Xani   # or wherever the git checkout lives
git pull

# 1) Media plane (coturn + LiveKit + nginx for wss://sfu.smilee.online)
sudo bash infra/rtc/deploy.sh
# → creates /opt/xani/rtc/.env with secrets
# → docker: xani-turn, xani-rtc-redis, xani-sfu
# → installs: sudo xani-rtc-deploy

# 2) Identity picks up the same secrets + runs migrations (incl. push tokens)
sudo bash backend-services/dev/update-server.sh
# → or: sudo xani-deploy
```

DNS already correct (all → `168.144.65.62`):
- `api.smilee.online`, `sfu.smilee.online`, `turn.smilee.online`

**Typo watch:** hostname is `turn.smilee.online` (one dot), not `turn.smilee..online`.

## Verify

```bash
docker ps | grep xani-
curl -fsS https://sfu.smilee.online/          # OK
curl -fsS https://api.smilee.online/healthz
# After xani-deploy, identity log must NOT warn "TURN not configured" / "SFU not configured":
journalctl -u xani-identity -n 40 --no-pager
```

ICE check: open https://webrtc.github.io/samples/src/content/peerconnection/trickle-ice/
with servers from `GET https://api.smilee.online/v1/calls/ice` (authed).

## Firebase FCM (incoming call when app is closed)

Credentials live in **Postgres `app_settings`** (`push.fcm_credentials`), not a file on disk.
Rotate anytime from the admin API / dashboard — identity reloads within one send (no restart).

Do **not** paste the service-account JSON into chat.

### One-time: store the Firebase JSON in the DB

1. Firebase Console → Project settings → Service accounts → **Generate new private key**
   (saves `*-firebase-adminsdk-*.json` on your PC).
2. Get an access token for a user with permission `admin.manage_settings`.
3. From your PC (PowerShell / bash) — file never needs to land on the droplet:

```bash
# Replace TOKEN and the JSON path. Host: api.smilee.online (or your identity URL).
curl -fsS -X PUT "https://api.smilee.online/v1/admin/settings/push/fcm" \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @"C:\path\to\firebase-adminsdk.json"
```

4. Confirm (safe — no private key in response):

```bash
curl -fsS "https://api.smilee.online/v1/admin/settings/push/fcm" \
  -H "Authorization: Bearer TOKEN"
# → {"fcm":{"configured":true,"project_id":"...","default":"default","account_ids":["default"]}}
```

5. Identity logs `push: FCM ready project=<id>` on the next invite (or restart once after deploy of this change).

Optional later: PUT a multi-account wrapper instead of a bare SA file:

```json
{
  "default": "android",
  "accounts": [
    { "id": "android", "service_account": { "...full firebase json..." } },
    { "id": "ios",     "service_account": { "...another sa..." } }
  ]
}
```

### Clients

- **Android**: add the app in Firebase, drop `google-services.json` in `client-apps/android-client/app/`, enable Cloud Messaging API.
- **iOS** later: APNs key in Firebase + `GoogleService-Info.plist`.
- App registers: `POST /v1/devices/push-token` `{ "token", "platform": "android"|"ios" }`.
- On `call_invite`, FCM high-priority data message to every registered device.

Optional bootstrap only: `FCM_CREDENTIALS_FILE=/opt/xani/secrets/firebase-fcm.json` if the DB row is still null.

## Day-to-day

```bash
sudo xani-rtc-deploy   # pull + refresh TURN/SFU only
sudo xani-deploy       # pull + migrate + rebuild identity (also re-wires RTC + FCM)
```
