-- Read-only audit for the Live Time reward bugs described by ops:
--   1) more rewards paid in a business day than the version's own
--      MaxPerDay (the "4 instead of 2" bug — a backlog hour from an older
--      per-host cycle counted against a fresh counter instead of the same
--      day's cap);
--   2) the same user paid by two account-age-gated campaigns (e.g. New
--      Signup and Weekly) for hours that land in the same business day,
--      which should be mutually exclusive by signup age.
--
-- Nothing here writes, locks, or deletes. Every day label is the business
-- day the reward was PAID (earned_at), the same clock issue() enforces the
-- MaxPerDay cap with — not reward_day (the day the hour was reached), which
-- is a different number for a backlog hour.
--
-- Usage: psql "$DATABASE_URL" -f overpaid_and_double_policy.sql
-- Adjust :tz / :day_start_min below if your live_time.day_tz /
-- live_time.day_start settings differ from the defaults read here.

\set tz `psql "$DATABASE_URL" -tAc "SELECT coalesce((SELECT value FROM app_settings WHERE key = 'live_time.day_tz'), 'UTC')"`
\set day_start_min `psql "$DATABASE_URL" -tAc "SELECT coalesce(extract(epoch from (SELECT value::time FROM app_settings WHERE key = 'live_time.day_start'))::int / 60, 0)"`

-- One row per (campaign, user, business pay-day): how many earn rows,
-- compared against that version's own configured MaxPerDay (0 = no cap
-- configured, excluded).
WITH pay_day AS (
    SELECT
        l.id, l.campaign_id, l.user_id, l.amount, l.asset, l.earned_at, l.level_no,
        (l.earned_at AT TIME ZONE :'tz' - make_interval(mins => :day_start_min))::date AS business_day
    FROM reward_ledger l
    WHERE l.entry_kind = 'earn' AND l.status NOT IN ('cancelled', 'expired')
),
capped AS (
    SELECT v.campaign_id, v.max_per_day
    FROM reward_policy_versions v
    WHERE v.max_per_day > 0
    -- the version active at the time of payment may have changed since;
    -- this reads the latest configured cap per campaign as a reference
    -- point for a human reviewing the report, not as the exact historical
    -- rule in force on every single row.
    ORDER BY v.campaign_id, v.effective_from DESC NULLS LAST
)
SELECT
    p.campaign_id,
    c.name AS campaign,
    p.user_id,
    p.business_day,
    count(*) AS rewards_this_day,
    cap.max_per_day,
    sum(p.amount) AS total_amount,
    array_agg(p.asset) AS assets,
    array_agg(p.id ORDER BY p.earned_at) AS ledger_ids
FROM pay_day p
JOIN reward_campaigns c ON c.id = p.campaign_id
LEFT JOIN LATERAL (
    SELECT max_per_day FROM capped WHERE capped.campaign_id = p.campaign_id LIMIT 1
) cap ON true
GROUP BY p.campaign_id, c.name, p.user_id, p.business_day, cap.max_per_day
HAVING cap.max_per_day > 0 AND count(*) > cap.max_per_day
ORDER BY p.business_day DESC, count(*) DESC;

-- Same user, same business pay-day, paid by two or more campaigns whose
-- ACTIVE version (at the time) gates on ACCOUNT_AGE — i.e. New Signup and
-- Weekly (or any other pair built the same way) both paid for the same day.
WITH pay_day AS (
    SELECT
        l.id, l.campaign_id, l.version_id, l.user_id, l.amount, l.asset, l.earned_at,
        (l.earned_at AT TIME ZONE :'tz' - make_interval(mins => :day_start_min))::date AS business_day
    FROM reward_ledger l
    WHERE l.entry_kind = 'earn' AND l.status NOT IN ('cancelled', 'expired')
),
age_gated AS (
    SELECT p.*
    FROM pay_day p
    JOIN reward_policy_versions v ON v.id = p.version_id
    WHERE v.conditions::text LIKE '%ACCOUNT_AGE%'
)
SELECT
    user_id,
    business_day,
    count(DISTINCT campaign_id) AS campaigns_paid,
    array_agg(DISTINCT campaign_id) AS campaign_ids,
    sum(amount) AS total_amount,
    array_agg(id ORDER BY earned_at) AS ledger_ids
FROM age_gated
GROUP BY user_id, business_day
HAVING count(DISTINCT campaign_id) > 1
ORDER BY business_day DESC, campaigns_paid DESC;
