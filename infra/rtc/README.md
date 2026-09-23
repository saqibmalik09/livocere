# Xani calling + live: media plane

Signalling lives in the identity service (`/v1/calls/*`, `/v1/live/*`, frames
on `/v1/profile/stream`). This folder runs the two things media needs that we
host ourselves: a TURN relay (coturn) and an SFU (LiveKit OSS) with its HLS
egress. No vendor account, no per-minute bill.

## Install (one Linux box, Ubuntu 22.04+)

1. Docker + Compose: `curl -fsSL https://get.docker.com | sh`
2. DNS: `turn.<domain>` and `sfu.<domain>` → this box's public IP.
3. Certs: `apt install certbot && certbot certonly --standalone -d turn.<domain> -d sfu.<domain>`
4. Firewall (ufw or cloud security group):
   - TCP 3478, 5349 (TURN), 7880, 7881 (SFU)
   - UDP 3478, 49152–65535 (TURN relay), 50000–60000 (SFU)
5. `cp .env.example .env` and fill every value. Generate secrets with
   `openssl rand -hex 32`.
6. `docker compose up -d`
7. Put the same secrets in the identity service environment:

```
RTC_TURN_HOST=turn.<domain>
RTC_TURN_SECRET=<same as RTC_TURN_SECRET>
RTC_SFU_URL=wss://sfu.<domain>
RTC_SFU_KEY=<same as RTC_SFU_KEY>
RTC_SFU_SECRET=<same as RTC_SFU_SECRET>
RTC_LIVE_HLS_BASE=https://cdn.<domain>/live     # nginx/CDN serving RTC_HLS_DIR
```

8. Restart identity; its startup log stops warning that TURN / SFU are unset.

Put `sfu.<domain>` behind nginx TLS (proxy to 127.0.0.1:7880 with WebSocket
upgrade) so phones connect over `wss://` on 443.

## Verify

- TURN: `docker run --rm --net host instrumentisto/coturn turnutils_uclient -T -u <exp:uid> -w <hmac> turn.<domain>` or open
  https://webrtc.github.io/samples/src/content/peerconnection/trickle-ice/ with
  a credential from `GET /v1/calls/ice`.
- SFU: `curl https://sfu.<domain>/` returns `OK`.

## Scaling later (no config redesign)

- TURN: more boxes behind the same DNS name (round-robin or GeoDNS). Stateless.
- SFU: more LiveKit nodes pointing at one shared Redis; rooms are placed by load.
- Viewers past `RTC_LIVE_SFU_SEATS` never touch the SFU: they read HLS from the CDN.
- Signalling: identity already shards calls in-process; the shared cache step is
  documented in `internal/call/registry.go`.

## Client media stack (what to install on the build machines)

The apps compile and run today with calling reported as "unavailable on this
build". Signalling, ring/accept/decline, busy, missed, reconnect timers and the
whole UI are live; only the media engine is behind a flag so nobody has to
download a 300 MB toolchain to build the app.

Android (`client-apps/android-client`):

1. Build libwebrtc for Android once (Google's `depot_tools` → `fetch webrtc_android`
   → `gn gen out/Release --args='target_os="android" is_debug=false'` →
   `ninja -C out/Release libwebrtc`), or take the `libwebrtc.aar` produced by
   `tools_webrtc/android/build_aar.py`. Drop it in `app/libs/`.
2. Drop the LiveKit Android client AAR (`livekit-android`, Apache-2.0, talks to
   *our* SFU only) in `app/libs/` as well.
3. Build with `XANI_RTC=1` (env or `gradle.properties`). That swaps
   `src/rtc-stub` for `src/rtc` (`WebRtcPeer.kt`, `LiveKitRoom.kt`).

iOS (`client-apps/ios-client`):

1. Build `WebRTC.xcframework` from the same libwebrtc checkout
   (`tools_webrtc/ios/build_ios_libs.py`) and the LiveKit Swift client as a
   local package; add both to `project.yml` under the app target.
2. `RtcEngineFactory` compiles the adapter behind `#if canImport(WebRTC)`; add
   `Features/Call/Rtc/WebRtcEngine.swift` mirroring `WebRtcPeer.kt`.

Shared policy core (`client-apps/native-core/xani-rtc`): CMake ≥ 3.22 + a
C++17 compiler. `cmake -B build && cmake --build build && ctest --test-dir build`
runs the call state machine and bitrate ladder tests. Pass
`-DXANI_RTC_WEBRTC_DIR=<libwebrtc out dir>` to also build the media adapter.

## What is not here yet

- Client Firebase Messaging wiring (post token to `/v1/devices/push-token`). Server
  FCM send is ready once credentials are stored via
  `PUT /v1/admin/settings/push/fcm` (Postgres `app_settings`) — see [SMILEE.md](SMILEE.md).
- Group-call grid UI (today the call surface shows one remote participant big and
  the rest as a count; the room engine already exposes every participant's view).
- OS push for iOS VoIP (APNs PushKit) — FCM alert path works; PushKit is a later polish.
