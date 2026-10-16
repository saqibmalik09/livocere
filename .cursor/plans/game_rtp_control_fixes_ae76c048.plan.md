---
name: Game RTP control fixes
overview: Close the uncontrolled-payout holes that let rare users win millions, fix the bugs keeping most users below their configured return, and add a per-user win-control layer (user override + org default) on top of the existing org/game RTP system.
todos:
  - id: crown-control
    content: "Teen Patti Pro: fold crown liability into payoutIfWin and hard-block over-budget trail/SF hands"
    status: pending
  - id: greedyking-gap
    content: "GreedyKing: snapshot stakes at spin, pay only snapshotted stakes, replace slot-1 fallback with RTP re-pick (also Lucky77/CrazyFruit fallbacks)"
    status: pending
  - id: exposure-at-bet
    content: "Bet-time exposure limits: reject/cap bets whose max liability (bet x highest multiplier) exceeds per-round / per-player exposure config"
    status: pending
  - id: hard-cap-filter
    content: Make 120% lifetime cap and exposure caps HARD candidate filters at selection time; cover missing-stat/new players
    status: pending
  - id: settlement-validator
    content: "Shared settlement validator before every GameWinnersRecord creation (all 8 games, crown, free spins): verify invariants, alert on breach, documented clamp policy; retries always pay the committed amount"
    status: pending
  - id: greedy-knobs
    content: Fix Greedy config cache dropping winnerSharePercent/winnerTargetRtpPercent
    status: pending
  - id: remove-debug
    content: Remove 127.0.0.1:7840 fetches, appendFileSync debug logger, and per-round log dumps from hot paths
    status: pending
  - id: cliff-taper
    content: Taper the over-cap dampening so jackpot winners degrade to funder RTP instead of near-zero for 90 days
    status: pending
  - id: billing-align
    content: Billing queries count only isRewarded=1 payouts to match steering
    status: pending
  - id: steer-committed
    content: Steer on COMMITTED payouts (count type=2 rows at creation, excluding only terminal failures) so late isRewarded flips stop causing multi-day claw-back oscillation
    status: pending
  - id: recovery-limits
    content: "Bound recovery: max claw-back depth per day + guaranteed minimum hit-rate during recovery — zero-payout walls become impossible"
    status: pending
  - id: high-target-headroom
    content: Fix derived bounds at high targets (95%+) where MIN_HOUSE_EDGE floor and MAX_USER_RTP ceiling collapse into permanent no-pay mode
    status: pending
  - id: dry-streak
    content: Per-user max dry-streak guarantee (org-configurable) — no player loses K bets in a row with zero wins
    status: pending
  - id: lifetime-rollup
    content: "True-lifetime player stats via monthly rollup table (cheap queries forever) so winner designation, profit-kept rule, and the hard cap hold across a full YEAR, not just the 90-day window"
    status: pending
  - id: configurable-player-cap
    content: "Player lifetime RTP hard cap configurable per org (default 120, platform max 130) — enforced as hard filter + settlement validator, so no user ever crosses it"
    status: pending
  - id: win-rotation
    content: "Cadence-based win rotation: recent-win cooldown + per-user daily budget share cap, replacing self-extinguishing RTP-distance need as the primary spread signal; org knob distributionMode SPREAD|CONCENTRATED"
    status: pending
  - id: user-override-schema
    content: Add per-user win-class/target-RTP fields (expand-only migration) and org gating flag
    status: pending
  - id: user-override-engine
    content: Thread per-user overrides through fairness context and designateWinners
    status: pending
  - id: user-override-api
    content: Admin endpoints to view/set per-user win control, permission-guarded
    status: pending
  - id: bet-size-neutrality
    content: "Win probability must be bet-size-neutral: remove payout-size penalties from the probability curve (exposure enforced at bet time / hard limits only); invariant monitor tracks win-rate by bet-size decile"
    status: pending
  - id: dashboard-user-metrics
    content: "Dashboard: per-user win metrics — daily winners count (6/10 jeete), avg user day RTP, hit-rate, dry-streak max — alongside org RTP"
    status: pending
  - id: dashboard-label-fix
    content: "Fix inverted player P/L labels (user at 0.24% RTP shows 'Profitable'): separate User P/L and Org P/L columns, status from user perspective"
    status: pending
  - id: tenant-readonly
    content: "Tenant dashboards become DATA-ONLY: server-side block on all tenant writes to RTP/suggested/multipliers/game settings (superadmin-only), suggested layer hidden from tenant payloads; tenants see analytics only"
    status: pending
  - id: invariant-monitor
    content: "Scheduled invariant monitor: per-org/per-game RTP drift, over-cap players, validator breaches reported daily so regressions surface in hours, not weeks"
    status: pending
  - id: lifecycle-schema
    content: "Org/user lifecycle (honeymoon) fields: launch boost RTP + taper by stake volume, per-user first-stake honeymoon (expand-only migration)"
    status: pending
  - id: lifecycle-engine
    content: Apply lifecycle boost as a deterministic target-RTP adjustment in resolveRtpTargetsFromSettings / fairness need weights, tapering on cumulative stake
    status: pending
  - id: exclude-internal
    content: Flag internal/test accounts and exclude them from steering stats and dashboards
    status: pending
  - id: sim-verify
    content: Extend simulators to prove caps hold and profit distribution matches targets; lint/build/test
    status: pending
isProject: false
---

# Fix runaway wins and add per-user win control

All work is in `wave-game-backend`. Root causes found (details in chat): Teen Patti Pro crown pays ×25 outside the RTP controller; GreedyKing pays late bets the controller never budgeted and falls back to an uncontrolled slot-1 payout; all player caps are soft weight-dampens with no absolute clamp; Greedy's config cache drops the admin winner knobs; debug `fetch`/`appendFileSync` calls sit in the production round path; and no per-user control exists.

## Production data confirms the diagnosis (7-org dashboard snapshot)

- Teen Patti Pro (game 81) is the single worst offender and is BIMODAL across orgs: 104.4% vs 95 target (Maxlive2, -847k), 143.6% and 143.6% on tiny volume (Lamet, Zevo), but also 7.0% and 66.3% (Merilive, MimChat). Exactly the signature of the crown side lane: uncontrolled ×25 spikes when trail lands, near-total crown-stake loss when the soft dampen suppresses it. No other game shows this spread.
- Players above the "hard" 120% lifetime cap exist in production: 144.9% (+861k), 143.6%, 128.9%, 116.7% (+1.7M) — proof the cap is a soft dampen that softmax randomness walks past, and that missing-stat players bypass it.
- Small-volume orgs/games drift furthest from target (Lamet 93.4% vs 80 target; Lucky77 there at 120.5%) — thin samples ride the prior and the sparse-round legacy path.
- High-volume orgs run consistently 3–7 points ABOVE target (Wave Live games at 82–90% vs 80) — day-band asymmetry plus fairness boosts plus recovery-sweeper payout flips the controller sees late.
- Everyone else is clustered at 70–98% with almost no one in real profit — the winner-concentration layer is not delivering its 65%-in-profit cohort (Greedy ignores the knobs entirely; elsewhere targets of 80% make it mathematically impossible).
- Steering stats are polluted by internal accounts ("Official Live Monitor" 46.5M stakes at 109.2%, "OFFICIAL SUPER ADMIN" 23M): test traffic consumes and distorts the real players' payout budget.

## Round flow with the holes marked

```mermaid
flowchart LR
  bets[Bets collected] --> pick["chooseWinningPotByRtp (steered)"]
  pick --> pay[Payout = bet x mult]
  bets -.late bets after spin.-> pay
  pick -.spin timeout: slot-1 fallback, no RTP.-> pay
  pick -.crown hand type picked after pot, x25 uncontrolled.-> pay
  pay --> rec["Bet rows type=2 isRewarded"]
  rec -.pending/failed rows invisible to steering.-> pick
```

## Phase 1 — Stop the bleeding (uncontrolled payout paths)

- **Teen Patti Pro crown** ([teenpattipro.service.ts](c:\projects\wave-game-backend\src\games\teen-patti-game\teenpattipro\teenpattipro.service.ts) ~1534–1554, [teenpattipro-cards.util.ts](c:\projects\wave-game-backend\src\games\teen-patti-game\teenpattipro\teenpattipro-cards.util.ts) ~426–463): include projected crown liability in each pot's `payoutIfWin`, and make `pickWinningHandType` HARD-exclude trail/straightFlush when `crownPayout > affordablePayout` or when it would push the bettor past the 120% lifetime cap (today it only soft-dampens weights).
- **GreedyKing spin/pay gap** ([greedyking.service.ts](c:\projects\wave-game-backend\src\games\greedyking\greedyking.service.ts) ~349, ~813, ~1186): snapshot stakes at spin time and pay only those stakes (or close betting at spin); replace the missing-spin fallback (`winningSlotId: 1`, pays group uncontrolled) with a safe recovery: re-run the RTP selector on current stakes, and if that also fails, deterministically pick the lowest-liability outcome and write an audit log entry — never an arbitrary default winner. Apply the same fallback fix to Lucky77 (~969) and CrazyFruit (~1051).
- **Three-layer exposure control** (replaces the earlier "clamp at payout time" idea — a payout must never be silently truncated after a bet was accepted):
  1. **Bet time (before money is taken)**: new shared exposure check in the bet queues — reject or cap a bet when `bet x highest multiplier it can trigger` would exceed the per-round / per-player exposure limits (org-configurable on `GameSettings`, platform ceiling as default). Limits are enforced where the player can still react, so every accepted bet is payable in full.
  2. **Selection time (the controller)**: in `chooseWinningPotByRtp`, make the 120% lifetime cap and the exposure caps HARD filters — exclude non-compliant pots whenever at least one compliant pot exists (today it is a x0.001 dampen that weighted-random can walk past; production shows players at 128–145%). Cover `lifeStake=0`/missing-stat players via the young-player path instead of skipping caps.
  3. **Settlement time (shared validator, invariant not truncation)**: one `validateSettlement()` helper called before EVERY `GameWinnersRecord` creation — all 8 games, Teen Patti Pro crown, FruitBlast free spins. It recomputes expected payout from stake x configured multiplier, checks round/player/org exposure, and on breach: logs an auditable violation + alerts, and applies a single documented settlement policy (pay up to the pre-declared limit, flag the remainder for superadmin review). Retries and the recovery sweeper always pay exactly the committed `GameWinnersRecord` amount — never re-clamped, so idempotency and ledger consistency are untouched.

## Phase 2 — Fix why configured RTP is not delivered

- **Greedy config cache drops winner knobs** ([greedy.service.ts](c:\projects\wave-game-backend\src\games\greedy\greedy.service.ts) ~2391–2411): include `winnerSharePercent` / `winnerTargetRtpPercent` in the cached config object so `resolveWinnerConcentration` sees admin values.
- **Remove debug code from hot paths**: all `fetch('http://127.0.0.1:7840/...')` blocks in [house-rtp.util.ts](c:\projects\wave-game-backend\src\games\house-rtp.util.ts) (~1440–1498) and [teenpatti.service.ts](c:\projects\wave-game-backend\src\games\teen-patti-game\teenpatti\teenpatti.service.ts) (2053, 2097); the `appendFileSync` debug logger in teenpattipro.service.ts (~82–109); downgrade per-round `logger.log` dumps to debug level.
- **Soften the post-win cliff**: replace the flat ×0.001 dampen for players over 120% lifetime with a taper (e.g. scale dampening by how far over cap they are) so a jackpot winner degrades to funder-level RTP (~85–90%) instead of near-zero win chance for 90 days — fixes "win today, lose the whole year" complaints.
- **Align billing with steering**: billing aggregations in [admin.service.ts](c:\projects\wave-game-backend\src\admin\admin.service.ts) (~1535) and [backup.service.ts](c:\projects\wave-game-backend\src\admin\backup.service.ts) (~390) must count only `type=2 AND isRewarded=1`, matching `getHouseProfitStats` — otherwise org reports show losses the engine never steered for.
- **Steer on committed liability, not credit status** (root cause of the observed "pays 1 day, then dead for 3–7 days" cycle): `getHouseProfitStats` counts a payout only once `isRewarded=1`. Payouts stuck at `0/2/3` are invisible to steering until the recovery sweeper flips them — the controller overpays while blind, then "discovers" the payouts late, sees the window over target, and slams recovery mode for days. Fix: steering counts every committed `type=2` row at creation (excluding only terminal failures past the retry cap), so the controller sees money the moment it is owed, never retroactively. Billing keeps `isRewarded=1` (real money only); steering uses committed liability.
- **Bounded recovery — no zero-payout walls**: even after the above, a legitimately over-target window must never produce dead days. Two hard bounds in `chooseWinningPotByRtp`: (a) recovery may aim at most `RECOVERY_MAX_DAILY_CLAWBACK` points below target per rolling day (claw-back spreads over more days instead of killing one day), and (b) a minimum hit-rate guarantee — in any recovery round, a paying pot must win at least every N rounds (the `LOW_EDGE_PAYOUT_DAMPEN` ×0.05 path and empty-pot preference are capped so "the cabin nobody bet on" cannot win repeatedly).
- **High-target headroom fix**: for orgs steered at 95–98% user RTP (Maxlive2 is at 97–98%), the derived bounds collapse: `TARGET_MIN_HOUSE_EDGE` bottoms at 2% and `MAX_USER_RTP` caps at 99%, so normal variance constantly trips the "NEVER pay winners" floor and the recovery hard-block — exactly the reported "once RTP reaches 90–99%, nobody wins anymore". Recompute these bounds proportionally to the target (headroom scales with `1 − target`) so high-RTP orgs oscillate gently around target instead of slamming between pay-all and pay-none.

## Phase 3 — Per-user win control (new, product ask)

- **Schema (expand-only migration, master)**: add nullable `personalWinnerClass` (`WINNER | FUNDER | AUTO`) and `personalTargetRtpPercent` to `User`; add `defaultWinnerSharePercent`-style org default already exists (`winnerSharePercent`) — add `userRtpOverridesEnabled` flag on `Organization` if gating is wanted.
- **Engine**: in `designateWinners` / `computePotFairness` ([house-rtp.util.ts](c:\projects\wave-game-backend\src\games\house-rtp.util.ts)), accept a per-player override map in `RoundFairnessContext`; an explicit `WINNER` override forces designation with the personal target RTP, `FUNDER` forces funding class. Load overrides in `getPlayerDayStats` (one extra indexed query on the same user set).
- **Admin API**: new endpoints in [admin.controller.ts](c:\projects\wave-game-backend\src\admin\admin.controller.ts) to get/set a user's win class and personal target (org-scoped, permission-guarded), resolution order: user override → game setting → org default → code default.
- **Guardrails on overrides**: user settings are keyed and queried by `(appKey, userId)` — tenant isolation identical to `playerStatKey`, one tenant can never see or set another tenant's users. Personal targets are clamped server-side to the platform lifetime hard cap (120%) and to the org's exposure limits — an override can bias WHO wins within the org's payout budget, it can never create budget or bypass the settlement validator.
- **Per-user dry-streak guarantee** (the "each user" experience floor): org-configurable `maxDryStreak` (e.g. 8 bets) — a player who has lost that many consecutive bets (with stake above a dust threshold) gets forced win-priority on their next qualifying rounds, budgeted within the round's recovery/payout allowance. Deterministic and cheap (consecutive-loss counter per `(appKey, userId)` alongside the existing day stats). This turns "sirf loss, kabhi winning nahi" into a guaranteed cadence of small wins for EVERY user, independent of the org-level RTP state.
- **Cadence-based win rotation (fixes the structural decay of every previous spread fix)**: today's fairness boosts are RTP-DISTANCE based — a player's "need" goes to zero the moment they get wins, so any spread fix self-extinguishes within days (observed: 8/10 users winning for 3–5 days, then back to 1–2). Replace the primary spread signal with WIN RECENCY, which never extinguishes:
  - **Recent-win cooldown — rounds-based, randomized, NEVER day-alternating**: the cooldown is measured in a handful of the player's own ROUNDS (e.g. 5–15, jittered), not in days, and rotation is weighted-random, not strict turn-taking. Three rules make the pattern invisible and the experience fair: (a) within ANY single day every active player still lands several small wins (the hit-rate guarantee is per-session, independent of rotation), so a net-negative day feels like "thoda kam" never "sab kuch haar gaya"; (b) consecutive winning days are allowed — rotation shifts probability, it never forbids; (c) post-win protection: a player who had a winning day is never slammed below a per-user day floor (e.g. 95% day RTP) the next day — claw-back of their surplus spreads over many days through the normal budget, so "jeeta to agle din zabardasti harwaya" cannot happen structurally.
  - **Per-user daily budget share cap**: no single player may absorb more than `MAX_DAY_BUDGET_SHARE` (e.g. 30%) of the org-game's rolling-day payout budget — a HARD selection filter, not a dampen. This is what stops "one user rides the boost train from small balance to millions" at the distribution level (exposure caps from Phase 1 stop it at the payout level).
  - **Org knob `distributionMode`**: `SPREAD` (cadence-first: everyone gets small wins at a steady rhythm; lifetime RTP still converges to target via budget sizing) or `CONCENTRATED` (current winner-cohort behavior: a designated share is pushed into visible lifetime profit). Default SPREAD for small/new orgs, since the winner-cohort math needs large player counts and whale volume to work.
  - **Whales are IN the rotation (SPREAD mode)**: unlike today's winner layer (whales permanently excluded from winner slots and parked as funders), cadence rotation treats large players the same as everyone — same win rhythm, and full winning DAYS when their rotation turn lands (bounded by the day budget, clawed back gently over following days via bounded recovery). Their lifetime average still sits slightly under 100% (volume funds the org margin — unavoidable math), but they experience regular wins, never a grind-down. Orgs that want a specific big player in sustained profit use the Phase 3 per-user `WINNER` override — an explicit, priced decision instead of silent behavior.

## Phase 4 — Lifecycle ("honeymoon") control, org + game + user level — no AI needed

Deterministic, realtime, auditable. The existing controller is already a feedback loop; we add a scheduled target adjustment on top. No ML model in the money path.

- **Schema (expand-only, master)**: on `Organization` (org default) and `GameSettings` (per-game override): `launchBoostRtpPercent` (e.g. 105), `launchBoostStakeBudget` (taper measured in cumulative org/game stakes, volume-based, not date-based, so quiet orgs are not cheated), `launchBoostEnabled`. On `User`: `honeymoonStakeBudget` consumed from first stake (org default field + per-user override).
- **Engine**: in `resolveRtpTargetsFromSettings`, compute effective target as a linear taper: `effTarget = boost - (boost - target) * min(1, cumStake / budget)` using the already-fetched steering stats (no new query for the org side; per-user honeymoon reuses `lifeStake` from `getPlayerDayStats`). Per-user honeymoon replaces today's hardcoded `NEW_PLAYER_NEED` / `YOUNG_PLAYER_STAKE` constants with the configured budget — new users win visibly at first, then converge to their class.
- **Admin API**: expose the lifecycle fields on the existing rtp-targets endpoints (superadmin actual layer), so "new company launches generous, then tightens to its default" is one setting instead of a manual two-step.
- **Internal accounts**: add `excludeFromRtp` flag on `User`; `getHouseProfitStats` / `getPlayerDayStats` / dashboards skip flagged accounts so monitor/admin traffic stops distorting the budget real players are steered against.

Where AI genuinely could help LATER (optional, offline only): a nightly analytics job that recommends knob values (per-org target, winner share, honeymoon budget) from churn/retention data for a human to approve. It must never pick winners in realtime — rounds resolve in milliseconds, and money-path decisions must be reproducible for audit/compliance.

## Phase 3b — Year-long distribution guarantees ("7/10 users 100%+, koi 130%+ nahi")

- **Budget math is explicit and configurable**: winners' surplus = funders' margin. With whale-heavy stake distributions (observed in production: top player holds 60–80% of org volume), 7/10 players in lifetime profit at ~105% requires org actual RTP ≈ 94–96% (org profit 4–6%), `winnerSharePercent ≈ 70`, `winnerTargetRtpPercent ≈ 105`. Lower RTP targets support proportionally fewer winners (90% ⇒ 5–6/10; 80% ⇒ 2–3/10). These presets go in the plan docs and the superadmin UI as guidance; the simulator validates each org's real stake distribution rather than assuming.
- **True-lifetime stats via rollup** (today "lifetime" = 90-day window, so a player's kept profit and the hard cap FORGET after 90 days — a January jackpot winner gets re-fed in May and can re-cross the cap): add a monthly per-player aggregate table (playerId, appKey, gameId, month, stakes, payouts — written by a scheduled job). Live queries read 90-day detail + rollup for the rest of history: year-long memory at constant query cost. Winner designation, profit-kept rule, and the hard cap then hold across a full year of random play.
- **Configurable player lifetime cap**: org-level `playerLifetimeRtpCapPercent` (default 120, platform max 130, min 100). Enforced three ways — hard candidate filter at selection, bet-time exposure check, settlement validator — so "koi user 130%+ kabhi na jaaye" is an invariant, not a tendency. The over-cap taper (Phase 2) still applies BELOW the cap so capped players degrade gracefully to ~target RTP instead of hitting a wall.

## Phase 4b — Bet-size neutrality and dashboard truth

- **Bet-size-neutral win probability** (real pattern in today's code: every penalty in `chooseWinningPotByRtp` — exposure cap, budget distance, recovery dampen — scales with `payoutIfWin`, which scales with the player's bet, so RAISING your bet LOWERS your win chance; players detect "bada lagao to haarta hoon"): restructure scoring so the day budget controls win frequency/size over TIME, while within a round the probability of a given player winning does not depend on their bet size. Absolute exposure limits are enforced at bet time (Phase 1) and as hard filters — never as a sliding probability penalty. The invariant monitor reports win-rate by bet-size decile per org/game; neutrality is an asserted simulation metric, not an assumption.
- **Per-user win metrics on the dashboard** (today only org RTP exists): extend `bet-stats.service` / realtime-rtp report with — daily winners count ("aaj 6/10 users jeete"), average user day-RTP, per-user hit-rate (wins per bets), current max dry-streak, and distribution buckets (how many users at <80 / 80–95 / 95–105 / >105%). Same per-tenant scoping as existing reports.
- **Fix inverted player P/L presentation** (visible in production dashboard: a player at 0.24% RTP shows "Profitable", a player at 109% shows "Loss") — the status column is computed from the ORG's perspective but rendered on the player row. Split into explicit `User P/L` and `Org P/L` fields in the report payload; status label follows the USER's perspective. Backward compatible: new fields added, existing fields untouched (dashboard front-end switches to the new fields).
- **Tenant dashboards become DATA-ONLY — all control is superadmin-only (security + expectation management)**: tenants set "suggested" values the engine never uses, then complain the control is broken; and tenant-writable multipliers/game settings are an attack surface. Changes, enforced SERVER-SIDE (hiding UI is not enough):
  - All write endpoints that touch steering inputs — `PATCH organizations/:orgId/rtp-targets` (suggested layer), `POST game-settings/expected-ratios`, per-game `upsertGameSettings`/`resetGameSettings` (multipliers, pot weights, bet limits) — reject non-superadmin callers with a clear permission error. Routes stay (old clients get 403, nothing breaks), schema columns stay (expand-don't-contract); only the tenant write PATH is closed.
  - Tenant GET payloads stop exposing the suggested/actual steering numbers entirely (no targets, no multipliers) — a tenant cannot infer the house configuration.
  - What tenants DO see (read-only analytics from Phase 4b): total/today RTP as before, daily winners count ("aaj 6/10 jeete"), average user day-RTP, distribution buckets, per-user win-rate, dry-streaks, User P/L vs Org P/L. Data build karta hai trust; control sirf platform ke paas.
  - Per-user override endpoints (Phase 3) are superadmin-only from day one.

## Final requirements (locked)

- Suggested-RTP layer is hidden for EVERYONE (tenants and administrators). Only superadmin actual steering remains; dashboards show useful data instead: per-user average, per-tenant average winning percentage, date-wise and total.
- Every tenant has its own winning control per game. No central/global probability shared across tenants or games. No game ever reads another org's RTP stats — all steering stats are keyed by `(appKey, gameId)`.
- Future single-player and multi-player games plug into the same controller through one adapter surface (`RtpRoundInput` → pick + validate), inheriting all caps/rotation/validator behavior automatically.
- Over-winning is the primary invariant: no user over the configured lifetime cap, no round over its exposure limit, no uncontrolled payout path.

## Phase 5 — Durability: why past fixes decayed after a few days, and the counter

Past fixes failed late because they tuned soft weights (dampens, boosts) that stat windows erode as history shifts, while nothing watched for regression. Counter-measures:

- **Invariants over tuning**: the settlement validator and hard selection filters are binary rules that cannot drift — a breach is a logged event, not a slow leak.
- **Invariant monitor (scheduled job)**: daily per-org/per-game report — RTP vs target drift, players over the lifetime cap, validator violations, selector-fallback count, payout rows stuck in `isRewarded 0/2/3`. Surfaces a regression in hours instead of discovering it on a partner dashboard weeks later.
- **Full payout-path audit before "done"**: grep every `GameWinnersRecord` / `Bet type=2` creation site (all 8 game services, crown path, free spins, `payout-recovery.service.ts`, `syncPayoutRows`, manual admin retry) and confirm each goes through the validator or pays a previously validated committed amount. No path declared fixed without this sweep.

## Verification

- Extend the existing simulators ([greedy-simulator.ts](c:\projects\wave-game-backend\src\games\greedy\greedy-simulator.ts), fruitblast-simulator; add crown/GreedyKing coverage) to run 60-day, 1000-player scenarios including concurrent bets, low-volume sparse rounds, new-org cold starts, and jackpot events. Report MEASURED (not assumed): aggregate RTP per org, % of players in profit, max single payout, org exposure peaks, and invariant violations (must be zero). The 65%-in-profit claim is validated empirically per target-RTP setting, not taken as guaranteed.
- Re-confirm current repo state at implementation time (line numbers above are from today's audit — re-read each file before editing).
- Prisma migrations are expand-only; `npm run lint`, `npm run build`, `npm test` on touched modules; final summary is file-by-file with unresolved risks listed explicitly.

Intentionally NOT changed: debit path semantics, ledger/idempotency flow (deterministic win tx IDs, tenant INSERT IGNORE dedupe), tenant submitFlow contract, response/event shapes, existing org/game RTP endpoints. Per-tenant isolation stays absolute: every steering stat, setting, override, and limit is keyed by `appKey` — no cross-tenant blending anywhere (including the Greedy fallback query hole at ~953, which gets an explicit `appKey` filter).