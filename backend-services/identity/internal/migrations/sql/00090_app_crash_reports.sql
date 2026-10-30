-- +goose Up

-- Client crash reports, aggregated by fingerprint.
--
-- The app has always written the reason for its last death to a file on the
-- device (core/isolate/CrashLog.kt), but only ever dumped it to logcat, which
-- nobody can read on a user's phone. This is where it lands instead.
--
-- One row per distinct crash, NOT per report: a bug that kills 400k devices
-- is one row with reports=400k, which is both what triage actually wants to
-- read and what keeps a public write endpoint from being an unbounded insert
-- vector. The fingerprint is computed server-side from the exception class
-- and the first app frame, so a client cannot choose its own key and split
-- one bug across a million rows.
--
-- Nothing identifying is stored. CrashLog writes exception types, their
-- messages and app.xani stack frames only — never a message body, token, OTP
-- or anything the user typed — and the columns here are sized to match.
CREATE TABLE IF NOT EXISTS app_crash_reports (
    fingerprint TEXT        PRIMARY KEY,
    exception   TEXT        NOT NULL,
    message     TEXT        NOT NULL DEFAULT '',
    -- The first app.xani frame: the one line that says which feature died.
    frame       TEXT        NOT NULL DEFAULT '',
    -- One sample trace, kept from the most recent report.
    trace       TEXT        NOT NULL DEFAULT '',
    app_version TEXT        NOT NULL DEFAULT '',
    android     TEXT        NOT NULL DEFAULT '',
    device      TEXT        NOT NULL DEFAULT '',
    -- Reports, not devices: a phone in a crash loop sends one per launch.
    reports     BIGINT      NOT NULL DEFAULT 0,
    first_seen  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen   TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Set by an operator once a fix ships; a later report clears it so a
    -- regression resurfaces instead of staying quietly ticked off.
    resolved_at TIMESTAMPTZ
);

-- The admin list is "what is breaking now", newest first.
CREATE INDEX IF NOT EXISTS app_crash_reports_last_seen_idx
    ON app_crash_reports (last_seen DESC);

-- +goose Down

DROP INDEX IF EXISTS app_crash_reports_last_seen_idx;
DROP TABLE IF EXISTS app_crash_reports;
