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

### What you must upload (cannot be done from this chat)

Do **not** paste the service-account JSON into chat. From your PC:

1. Firebase Console → Project settings → Service accounts → **Generate new private key**
2. Upload to the droplet:
   ```bash
   scp path\to\firebase-adminsdk.json root@168.144.65.62:/tmp/firebase-fcm.json
   ```
3. On the server:
   ```bash
   sudo mkdir -p /opt/xani/secrets
   sudo mv /tmp/firebase-fcm.json /opt/xani/secrets/firebase-fcm.json
   sudo chmod 600 /opt/xani/secrets/firebase-fcm.json
   sudo chown xani:xani /opt/xani/secrets/firebase-fcm.json
   sudo xani-deploy
   ```
4. Confirm log: `push: FCM ready project=<id>`
5. **Android** (build machine): add the app in Firebase, drop `google-services.json` in `client-apps/android-client/app/`, enable Cloud Messaging API.
6. **iOS** later: APNs key in Firebase + `GoogleService-Info.plist`

Server already:
- `POST /v1/devices/push-token` `{ "token", "platform": "android"|"ios" }`
- On `call_invite`, FCM high-priority data message to every registered device

Client still needs Firebase Messaging SDK to obtain a token and POST it (next app build once `google-services.json` is in the tree).

## Day-to-day

```bash
sudo xani-rtc-deploy   # pull + refresh TURN/SFU only
sudo xani-deploy       # pull + migrate + rebuild identity (also re-wires RTC + FCM)
```
