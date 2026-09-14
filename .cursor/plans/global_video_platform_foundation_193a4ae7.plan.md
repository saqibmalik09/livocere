---
name: Global Video Platform Foundation
overview: Produce the canonical specification set (features, revised tech stack, architecture, capacity and cost model, weak-network strategy) with an opinionated stack that replaces Kafka, Spring Boot, Scala and R with cheaper and faster options, then implement in phases starting with Identity, Profile, Upload and Feed. No code in this phase.
todos:
  - id: vision
    content: "Write docs/00-VISION-AND-CONSTRAINTS.md: honest traffic math for 2B registered / 500M MAU / 100M DAU, the seven non-negotiables (no lag, no battery drain, no bad UI, no waiting, works on weak networks and low-end phones, cheap to serve, easy to change), and the per-DAU cost budget that every decision is measured against"
    status: pending
  - id: features
    content: "Write docs/01-FEATURES.md: the exhaustive feature inventory across TikTok, YouTube, Instagram and BigoLive surfaces, each entry tagged with its phase, its acceptance bar, and its low-end-device and weak-network behaviour"
    status: pending
  - id: techstack
    content: "Write docs/02-TECH-STACK.md: the revised stack per plane with the rejected alternatives and the reason each was rejected (Kafka to NATS plus Redpanda plus S3-backed log, Spring Boot to Quarkus native, Scala Flink to Java Flink, Spark analytics to ClickHouse, Redis to Dragonfly, OpenSearch plus separate ANN to Vespa, Istio to Cilium, drop R)"
    status: pending
  - id: adrs
    content: "Write docs/adr/ADR-0001 through ADR-0012: one short decision record per contested choice so the reasoning survives and can be revisited without re-litigating the whole stack"
    status: pending
  - id: architecture
    content: "Write docs/03-ARCHITECTURE.md: cell topology, the four planes (edge, transactional, realtime, media) and their hard boundaries, request and event flows, failure isolation and degradation contract per feature"
    status: pending
  - id: capacity
    content: "Write docs/04-CAPACITY-AND-COST-MODEL.md: derive shard counts, cache tiers and CDN commitments from the traffic math, and model the dominant cost lines (egress, storage, transcode) with the specific levers that cut each one"
    status: pending
  - id: weaknet
    content: "Write docs/05-WEAK-NETWORK-AND-LOW-END-DEVICES.md: device-class tiering, the sub-150 kbps ladder, QUIC plus BBRv3, Wi-Fi predictive prefetch, Lite build budget, and the measurable targets per device and network class"
    status: pending
  - id: datamodel
    content: "Write docs/06-DATA-MODEL.md: Snowflake ID scheme, Postgres schemas per cell, ScyllaDB keyspaces and partition keys, Dragonfly key layouts, ClickHouse tables, Vespa schemas, and the outbox and idempotency patterns"
    status: pending
  - id: roadmap
    content: "Write docs/07-ROADMAP-PHASES.md: phases P0 through P12 with entry and exit criteria, and the load and chaos gate each phase must pass before the next begins"
    status: pending
  - id: platform
    content: "Write docs/08-PLATFORM-AND-DEPLOYMENT.md: one image per service running identically on local kind and production EKS via the same Helm charts with environment overlays, Argo CD GitOps, Karpenter plus Graviton plus spot, and the env-var-only configuration contract"
    status: pending
  - id: security
    content: "Write docs/09-SECURITY-AND-COMPLIANCE.md: PASETO local verification, passkeys, device attestation, the anti-fake-account layer, E2EE design for DMs, data residency per region, and the regional compliance matrix"
    status: pending
  - id: repo-hygiene
    content: "Write a real README.md, convert .cursorrules.txt into .cursor/rules/architecture.mdc, and retire the *.md.txt files once docs/02-TECH-STACK.md supersedes tech-stack.md.txt"
    status: pending
---

# Global Video Platform: My Stack Verdict and Phased Plan

You asked me to stop treating `tech-stack.md.txt` as scripture and give you my own call. Here it is. This phase produces documents only, no code.

## 1. First, honest numbers

Some of the figures need correcting before they drive architecture, because sizing off wrong numbers is how you overbuild and go broke.

- "100K new users every second" would be 8.6 billion signups per day, more than the entire target user base. What is real: **peak registrations of roughly 30-60K/sec during a viral market launch**, and **token verifications of 1-2 million/sec** steady. Those are two completely different problems. Verification must be pure local cryptography at the edge with no database in the path. Registration must be a queued, idempotent write path that can absorb a burst without the identity database ever being the bottleneck.
- 100M DAU generating roughly **15B video views/day** is about **175K views/sec average and 700K/sec peak**.
- Feed API at 10 videos per response is roughly **17K rps average, 85K rps peak**. That is a small number, and it should be, because the feed is served from cache, not computed per request.
- Egress is the real monster: roughly **22 PB/day, 675 PB/month**. At negotiated volume pricing that is **$10-40M/year**, and it dwarfs your compute bill. Every codec and cache decision is really a decision about this line.

## 2. My verdict on the current stack

### Right calls, keeping them

Native Kotlin/Compose and Swift/SwiftUI with no cross-platform framework, one shared C++ core for media/crypto/transport, Go at the edge, ScyllaDB for the social graph and messages, PostgreSQL only where money and account state live, Flink for stateful streaming, PyTorch for models, and PASETO verified locally with the block bitmap carried in the token. That spine is sound.

### Changes I am making

- **Kafka out, three-tier messaging in.** You are right that Kafka is a bad fit here, but not only because of operational weight. Kafka cannot do per-user fanout, which is what chat, presence and notifications actually need; you would need millions of topics. So: **NATS JetStream** for realtime fanout, presence and signaling (millions of subjects, tiny footprint, request-reply built in, leaf nodes deployable at the edge); **Redpanda** for the durable ordered operational log (Kafka wire-compatible so Flink connectors work unchanged, C++ thread-per-core, no ZooKeeper, no JVM, no GC pauses, roughly a third of the hardware); and an **S3-backed Kafka-API log (AutoMQ or WarpStream)** for the 15B/day view-event firehose, because it eliminates inter-AZ replication traffic, and at that volume the inter-AZ bill alone would be millions per year.
- **Spring Boot out, Quarkus native in.** Same Java, same ecosystem, same hiring pool, but AOT-compiled to a native binary: tens of milliseconds to start instead of tens of seconds, and roughly 40 MB resident instead of 400 MB. That is what makes autoscaling actually responsive and cuts the cell-tier node count by a large factor.
- **Scala out of the streaming layer.** Flink deprecated its Scala API in 1.18 and is removing it. Writing new Scala Flink jobs in 2026 is building on a plank that is being sawn off. Java Flink, and one less language to hire for.
- **Spark out of analytics, ClickHouse in.** Spark batch for product analytics and counters is enormously expensive for what it returns. **ClickHouse** answers the same questions in milliseconds at a fraction of the cost, and an **Iceberg** lakehouse holds training data. Spark survives only for heavy ML feature backfills, where it is genuinely the right tool.
- **R dropped entirely.** A separate toolchain, separate hiring problem, and separate deployment story for statistical work that Python's scipy and statsmodels do fine, next to the models that already live in Python.
- **Redis to Dragonfly.** Redis-protocol compatible but multi-threaded, so one node does the work of many. For a feed cache holding pre-materialized pages for 100M DAU, the node-count reduction is material.
- **OpenSearch plus a separate vector database, to Vespa.** Vespa does approximate nearest neighbour, filtering, and first-pass ranking with tensor evaluation in one system, so search and feed candidate retrieval share infrastructure instead of being two clusters to run.
- **Istio to Cilium.** eBPF networking with mTLS and no sidecar per pod. At tens of thousands of pods, sidecars are a tax you pay in latency, memory and complexity for nothing.
- **Prometheus to VictoriaMetrics, and logs to ClickHouse instead of Elastic.** Same queries, roughly an order of magnitude less money at this cardinality.
- **Do not write your own SFU on day one.** Self-host **LiveKit** (Go, built on Pion, Apache 2.0) for live and calling. That is six-plus months of engineering you get back, and you can migrate the packet path to custom Pion later once you actually know your traffic shape.
- **Fixed H.264 ladder to per-title AV1/HEVC/H.264 with device-class tiering.** AV1 cuts bitrate 30-50% versus H.264, which comes straight off that $10-40M egress line and is also what makes weak networks usable. Old phones without AV1 hardware decode get H.264, Apple devices get HEVC, capable Android gets AV1. Per-title encoding rather than one ladder for everything saves another 20-30%.

### Missing from the spec, adding

Device attestation (Play Integrity and App Attest) and passkeys, because at 2B accounts the fake-account problem is an existential product problem, not a checkbox. Snowflake-style 64-bit IDs so nothing coordinates to allocate an identifier. The transactional outbox pattern so a database commit and an event publish cannot diverge. Tiered media storage with re-transcode-on-access for cold content, because keeping every rendition of every video hot would cost more than everything else combined. Karpenter with Graviton and spot instances. Argo CD for GitOps.

## 3. Target architecture

```mermaid
flowchart TB
    subgraph clients [Client Tier - native, no frameworks]
        Android["Android: Kotlin + Compose"]
        iOS["iOS: Swift + SwiftUI"]
        Core["shared-core-cpp: transport, codecs, GPU filters, crypto"]
        Android --> Core
        iOS --> Core
    end

    subgraph edge [Edge Plane - Go]
        GW["api-edge: HTTP/3, PASETO verify, no DB in path"]
        RT["realtime-edge: WebSocket + NATS leaf"]
        LK["LiveKit SFU: WebRTC ingest and fanout"]
    end

    subgraph cells [Cell Core - Quarkus native, per region]
        Identity["identity-cell"]
        Profile["profile-cell"]
        Ledger["ledger-cell: coins, gifts, payouts"]
    end

    subgraph svc [Service Plane - Go]
        Feed["feed-api"]
        Ingest["media-ingest"]
        Trans["transcode-orchestrator"]
    end

    subgraph data [Data Plane]
        PG[(PostgreSQL: money and account state)]
        Scylla[(ScyllaDB: graph, messages, timelines)]
        Dragon[(Dragonfly: sessions, counters, feed pages)]
        CH[(ClickHouse: analytics and logs)]
        S3[(S3 + multi-CDN + tiered storage)]
    end

    subgraph bus [Event Backbone]
        NATS[[NATS JetStream: fanout, presence, signaling]]
        RP[[Redpanda: durable operational log]]
        S3Log[[S3-backed log: view-event firehose]]
    end

    subgraph brain [Recommendation Plane]
        Flink["Flink Java: live signals"]
        Vespa["Vespa: ANN recall + first-pass rank"]
        Triton["Triton + TensorRT: PyTorch ranking"]
    end

    Core -->|QUIC| GW
    Core -->|WSS| RT
    Core -->|WebRTC| LK
    GW -->|gRPC| cells
    GW -->|gRPC| svc
    cells --> PG
    svc --> Scylla
    GW --> Dragon
    RT --> NATS
    cells --> RP
    Core -->|events| S3Log
    S3Log --> Flink
    RP --> Flink
    Flink --> Dragon
    Flink --> CH
    Flink --> Vespa
    Vespa --> Feed
    Triton --> Feed
    Ingest --> S3
    Trans --> S3
```

Boundaries that do not bend: session validation never crosses a cell boundary, native UI never touches transport or codecs, and every cross-service call has a declared fallback so one service failing degrades exactly one feature. If ranking is down, you get the cached feed page, never an error screen.

## 4. Weak networks and low-end phones

This is the requirement most teams treat as an afterthought and it is the one that decides whether you win the village and the second-tier city. It gets its own document and its own gates.

- **Device classing at first launch.** A short benchmark assigns a tier, and tier drives everything downstream: filter complexity, prefetch depth, decoder choice, animation budget, list window size. One codebase, four behaviours.
- **A ladder that goes genuinely low.** 144p and 240p AV1 at 80-150 kbps, plus an audio-first mode that keeps playing when video cannot. Most competitors bottom out around 360p and simply fail below that.
- **QUIC with BBRv3.** On lossy, high-RTT links this is dramatically better than TCP with CUBIC, which interprets packet loss as congestion and collapses throughput. This single change is worth more than most application-level optimisation on village networks.
- **Predictive prefetch on Wi-Fi and while charging.** Pull down the next session's feed videos when connectivity and power are free, then play from disk. This is what makes the app feel instant on a network where nothing should feel instant.
- **A Lite build with a hard budget.** Under 15 MB APK, no heavy GPU filter pipeline, cold start under 1.5 seconds on a 2019 budget device. Enforced in CI, so a regression fails the build rather than being discovered in a store review.
- **Segment sizing by network class.** Short 1-2 second CMAF chunks for live where latency matters, longer 4-6 second segments on high-RTT networks where per-request overhead dominates.
- **Zero-copy capture and playback.** Camera to GPU to hardware encoder with no CPU touching pixels, using AHardwareBuffer and SurfaceTexture on Android and CVPixelBuffer and IOSurface on iOS, all inside the C++ core. This is the whole battery story: CPU pixel processing is what drains batteries and heats phones.
- **GPU filters that scale down.** MediaPipe for face mesh and segmentation, quantized INT8 running on NPU or GPU via NNAPI, Core ML and the TFLite GPU delegate, with the shader pipeline in Vulkan and Metal behind one C++ interface. Filter tier follows device tier so a low-end phone gets a simpler effect at 30fps rather than a beautiful effect at 8fps.

## 5. Feature phases

`docs/01-FEATURES.md` holds the exhaustive inventory. The phase shape:

- **P0 Foundation.** Documents, protobuf contracts, platform, CI, observability, load and chaos harness. No product features.
- **P1 Identity.** Registration by phone, email, OAuth and passkey; OTP; multi-device sessions; device attestation; country, locale and consent capture; recovery; ban and appeal; rate limiting.
- **P2 Profile and graph.** Profile, avatar, bio, links, privacy modes, follow and unfollow, mutual friends, block, mute and restrict, close friends, counters, verification.
- **P3 Media pipeline.** Short-form upload; long-form resumable upload to 100 hours; per-title encoding; AV1, HEVC and H.264 ladders; thumbnails and sprites; chapters; auto-captions; moderation; copyright fingerprinting; drafts; scheduled publish.
- **P4 Playback and feed.** For You, Following, Friends and Nearby; the prefetching player; watch history; not-interested; data-saver and Lite; offline prefetch.
- **P5 Engagement.** Like, save, share in-app and external, threaded comments at scale, duet, stitch and remix, sounds, hashtags, notification centre.
- **P6 Inbox.** One-to-one chat, media messages, read receipts, typing, message requests, share-to-DM, optional end-to-end encryption, then group chat.
- **P7 Status and stories.** 24-hour ephemeral posts, close-friends audience, replies, highlights.
- **P8 Live and calling.** Live video and audio rooms, multi-guest, PK battles, the gifting economy on a double-entry ledger, leaderboards, live moderation, one-to-one and group video calling, screen share, live replay.
- **P9 Creation studio and AR.** Camera, Snapchat-style GPU filters and AR effects, beauty, segmentation, LUTs, multi-track editor, templates, green screen, effects marketplace, Lottie gift animation on the GPU.
- **P10 Discovery and search.** Universal search on Vespa, suggest, trending, sound and hashtag and effect pages, topic feeds.
- **P11 Long-form surface.** Subscriptions feed, playlists, watch later, quality selector, picture-in-picture, background audio, 4K and HDR, TV and web clients.
- **P12 Monetization and trust.** Ads, creator fund, paid subscriptions, shop, payouts, KYC, appeals, age gating, regional compliance, transparency reporting.

Live calling, streaming and animation land in P8 and P9 exactly as you wanted, but the C++ core interfaces they need are defined in P0 so nothing has to be torn up to add them.

## 6. Deliverables of this phase

Under `docs/`, all real markdown: `00-VISION-AND-CONSTRAINTS.md`, `01-FEATURES.md`, `02-TECH-STACK.md`, `03-ARCHITECTURE.md`, `04-CAPACITY-AND-COST-MODEL.md`, `05-WEAK-NETWORK-AND-LOW-END-DEVICES.md`, `06-DATA-MODEL.md`, `07-ROADMAP-PHASES.md`, `08-PLATFORM-AND-DEPLOYMENT.md`, `09-SECURITY-AND-COMPLIANCE.md`, plus `docs/adr/` with one short record per contested decision above so each can be revisited later on its own merits.

Repo hygiene alongside it: a real `README.md`, `.cursorrules.txt` converted to `.cursor/rules/architecture.mdc` so the constraints actually bind, and `tech-stack.md.txt` retired once `docs/02-TECH-STACK.md` supersedes it.

## 7. The cost discipline that makes this a business

Every phase carries a unit-economics target: **$0.03 to $0.08 of infrastructure per DAU per month**, which is $36M to $96M/year at 100M DAU. The levers, in order of impact: codec efficiency and per-title encoding, CDN cache hit ratio and multi-CDN steering, tiered storage with re-transcode-on-access, Graviton and spot for transcode, the S3-backed event log killing inter-AZ traffic, and Quarkus native shrinking the cell tier. A feature that cannot hit its slice of that budget does not ship, because "no complaint about high server cost" is a design constraint, not a wish.
