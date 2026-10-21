#!/usr/bin/env python3
"""Turn the previous app's MySQL dumps into legacy_role_claims rows.

Input: phpMyAdmin / mysqldump exports of the old Laravel database, two tables:

  users              id, name, email, code, reference_code, user_type_id, ...
  role_applications  role_type, parent_code, generated_code, status,
                     created_user_id, applied_by_user_id, agency_name, ...

Output: one Postgres SQL file with

  * a legacy_role_map seed row per distinct role_type seen (role_id NULL,
    enabled FALSE) so the dashboard can map each one to a live role, and
  * INSERT ... ON CONFLICT DO NOTHING into legacy_role_claims, one row per
    old user and old role_type (Rejected applications are dropped), and
  * INSERT ... ON CONFLICT DO NOTHING into legacy_balances, one row per old
    account holding coins or beans (coins -> coins, beans -> diamonds).

Nothing here knows the new role catalogue: the mapping old role -> live role
is operator data in the dashboard, so no role slug or id is hardcoded.

Run (stdlib only, no database access):

  python load_dump.py --users zevoliveusers.sql --apps role_applications.sql \
      --out legacy_role_claims.sql [--roles agency,bd]

Then on the server:  psql "$DATABASE_URL" -f legacy_role_claims.sql
Re-running is safe: the unique key (legacy_user_id, legacy_role) makes the
insert idempotent and the map seed never overwrites an operator's mapping.
"""

from __future__ import annotations

import argparse
import collections
import re
import sys
from typing import Iterable

INSERT_RE = re.compile(r"INSERT INTO `(\w+)`\s*\(([^)]*)\)\s*VALUES\s*", re.S)


# ----------------------------------------------------------------- parsing --

def parse_dump(text: str) -> dict[str, list[dict]]:
    """Return {table: [row dict, ...]} for every INSERT in a MySQL dump."""
    tables: dict[str, list[dict]] = collections.defaultdict(list)
    pos = 0
    while True:
        m = INSERT_RE.search(text, pos)
        if not m:
            break
        table = m.group(1)
        cols = [c.strip().strip("`") for c in m.group(2).split(",")]
        pos = m.end()
        for values in _tuples(text, pos):
            if values is None:
                break
            if len(values) != len(cols):
                raise ValueError(f"{table}: {len(values)} values for {len(cols)} columns")
            tables[table].append(dict(zip(cols, values)))
        pos = _skip_statement(text, pos)
    return tables


def _skip_statement(text: str, pos: int) -> int:
    """Move past the `;` that ends the VALUES list (quotes respected)."""
    quote = None
    i = pos
    n = len(text)
    while i < n:
        ch = text[i]
        if quote:
            if ch == "\\":
                i += 2
                continue
            if ch == quote:
                quote = None
        elif ch in ("'", '"'):
            quote = ch
        elif ch == ";":
            return i + 1
        i += 1
    return n


def _tuples(text: str, pos: int) -> Iterable[list | None]:
    """Yield each (...) tuple after VALUES until the statement ends."""
    i = pos
    n = len(text)
    while i < n:
        while i < n and text[i] in " \r\n\t,":
            i += 1
        if i >= n or text[i] != "(":
            yield None
            return
        i += 1
        row: list = []
        buf: list[str] = []
        quote = None
        token_quoted = False
        while i < n:
            ch = text[i]
            if quote:
                if ch == "\\" and i + 1 < n:
                    row_escape = text[i + 1]
                    buf.append(_unescape(row_escape))
                    i += 2
                    continue
                if ch == quote:
                    if i + 1 < n and text[i + 1] == quote:  # doubled quote
                        buf.append(quote)
                        i += 2
                        continue
                    quote = None
                    i += 1
                    continue
                buf.append(ch)
                i += 1
                continue
            if ch in ("'", '"'):
                quote = ch
                token_quoted = True
                i += 1
                continue
            if ch in (",", ")"):
                raw = "".join(buf).strip()
                row.append(raw if token_quoted else (None if raw.upper() == "NULL" else raw))
                buf = []
                token_quoted = False
                i += 1
                if ch == ")":
                    break
                continue
            buf.append(ch)
            i += 1
        yield row


_ESC = {"n": "\n", "r": "\r", "t": "\t", "0": "\0", "b": "\b", "Z": "\x1a"}


def _unescape(ch: str) -> str:
    return _ESC.get(ch, ch)


# ---------------------------------------------------------------- building --

STATUS_KEEP = {"approved", "pending"}


def build_claims(users: list[dict], apps: list[dict], only_roles: set[str] | None):
    by_id = {int(u["id"]): u for u in users if u.get("id")}
    by_code = {u["code"]: u for u in users if u.get("code")}

    # Dedupe emails: the old app allowed the same address on several accounts
    # (case differences). Keep one old account per lowercase email, preferring
    # the one that actually has applications, then the lowest id.
    app_count = collections.Counter(int(a["created_user_id"]) for a in apps if a.get("created_user_id"))
    chosen: dict[str, dict] = {}
    for u in sorted(users, key=lambda u: (-app_count.get(int(u["id"]), 0), int(u["id"]))):
        email = (u.get("email") or "").strip().lower()
        if not email or "@" not in email:
            continue
        chosen.setdefault(email, u)
    chosen_ids = {int(u["id"]) for u in chosen.values()}

    # One claim per (old user, role_type). Approved beats Pending; later rows
    # beat earlier ones only within the same status so a re-application that
    # was approved keeps its parent.
    claims: dict[tuple[int, str], dict] = {}
    dropped = collections.Counter()
    for a in apps:
        status = (a.get("status") or "").strip()
        role = (a.get("role_type") or "").strip().lower()
        uid = a.get("created_user_id")
        if not uid or not role:
            dropped["no_user_or_role"] += 1
            continue
        uid = int(uid)
        if status.lower() not in STATUS_KEEP:
            dropped[f"status_{status.lower() or 'empty'}"] += 1
            continue
        u = by_id.get(uid)
        if not u:
            dropped["user_missing"] += 1
            continue
        if uid not in chosen_ids:
            dropped["duplicate_email_account"] += 1
            continue
        key = (uid, role)
        prev = claims.get(key)
        rank = (status.lower() == "approved", int(a.get("id") or 0))
        if prev and prev["_rank"] >= rank:
            continue
        parent = by_code.get((a.get("parent_code") or "").strip())
        claims[key] = {
            "_rank": rank,
            "legacy_user_id": uid,
            "legacy_role": role,
            "legacy_status": status,
            "email": (u.get("email") or "").strip().lower(),
            "full_name": _display_name(u),
            "legacy_code": (u.get("code") or "").strip(),
            "legacy_parent_user_id": int(parent["id"]) if parent else None,
            "agency_name": (a.get("agency_name") or "").strip(),
            "whatsapp": (a.get("whatsapp_number") or "").strip(),
            "_parent_code": (a.get("parent_code") or "").strip(),
        }
    out = list(claims.values())
    if only_roles:
        out = _with_ancestors(out, only_roles, dropped)
    return out, dropped


def _with_ancestors(claims: list[dict], only_roles: set[str], dropped: collections.Counter) -> list[dict]:
    """Keep the wanted roles plus every upline above them.

    The sweeper climbs legacy_parent_user_id through legacy_role_claims to
    find the nearest upline who holds a role here, so a BD above an agency
    must be present even when only agencies are being placed. Ancestors stay
    harmless until their own role is mapped and enabled in the dashboard.
    """
    by_user: dict[int, list[dict]] = collections.defaultdict(list)
    for c in claims:
        by_user[c["legacy_user_id"]].append(c)
    keep_users: set[int] = set()
    for c in claims:
        if c["legacy_role"] not in only_roles:
            continue
        uid = c["legacy_user_id"]
        hops = 0
        while uid and uid not in keep_users and hops < 12:
            keep_users.add(uid)
            parents = {x["legacy_parent_user_id"] for x in by_user.get(uid, ()) if x["legacy_parent_user_id"]}
            uid = min(parents) if parents else None
            hops += 1
    kept = [c for c in claims if c["legacy_user_id"] in keep_users]
    dropped["role_filtered"] += len(claims) - len(kept)
    return kept


def _display_name(u: dict) -> str:
    """Old users carried several name columns; take the first non-empty."""
    for key in ("full_name", "nick_name", "name", "username"):
        v = (u.get(key) or "").strip()
        if v:
            return v[:120]
    first = (u.get("first_name") or "").strip()
    last = (u.get("last_name") or "").strip()
    return f"{first} {last}".strip()[:120]


# ------------------------------------------------------------------ output --

def q(v) -> str:
    if v is None:
        return "NULL"
    if isinstance(v, int):
        return str(v)
    return "'" + str(v).replace("\\", "\\\\").replace("'", "''") + "'"


def build_balances(users: list[dict], claims: list[dict]) -> list[dict]:
    """One row per old account with coins or beans, deduped by email like claims.

    Old `coins` become coins here; old `beans` become diamonds. Every other
    old counter (wallet, send/received beans, diamonds) is history, not money.
    """
    role_of = {c["legacy_user_id"]: c["legacy_role"] for c in sorted(claims, key=lambda c: c["_rank"])}
    seen_emails: set[str] = set()
    out: list[dict] = []
    for u in sorted(users, key=lambda u: (-(int(u.get("coins") or 0) + int(u.get("beans") or 0)), int(u["id"]))):
        email = (u.get("email") or "").strip().lower()
        if not email or "@" not in email or email in seen_emails:
            continue
        coins = int(u.get("coins") or 0)
        beans = int(u.get("beans") or 0)
        if coins <= 0 and beans <= 0:
            continue
        seen_emails.add(email)
        uid = int(u["id"])
        out.append({
            "legacy_user_id": uid,
            "email": email,
            "full_name": _display_name(u),
            "legacy_role": role_of.get(uid, ""),
            "coins": coins,
            "beans": beans,
        })
    return out


def write_sql(path: str, claims: list[dict], roles: Iterable[str], balances: list[dict]) -> None:
    cols = ["legacy_user_id", "legacy_role", "legacy_status", "email", "full_name",
            "legacy_code", "legacy_parent_user_id", "agency_name", "whatsapp"]
    bcols = ["legacy_user_id", "email", "full_name", "legacy_role", "coins", "beans"]
    batch = 500
    with open(path, "w", encoding="utf-8", newline="\n") as f:
        f.write("-- Generated by tools/legacy_roles/load_dump.py. Idempotent.\n")
        f.write("BEGIN;\n")
        for r in sorted(roles):
            f.write(f"INSERT INTO legacy_role_map (legacy_role) VALUES ({q(r)}) ON CONFLICT (legacy_role) DO NOTHING;\n")
        for i in range(0, len(claims), batch):
            f.write(f"INSERT INTO legacy_role_claims ({', '.join(cols)}) VALUES\n")
            rows = claims[i:i + batch]
            for j, c in enumerate(rows):
                f.write("  (" + ", ".join(q(c[k]) for k in cols) + (")" if j == len(rows) - 1 else "),") + "\n")
            f.write("ON CONFLICT (legacy_user_id, legacy_role) DO NOTHING;\n")
        for i in range(0, len(balances), batch):
            f.write(f"INSERT INTO legacy_balances ({', '.join(bcols)}) VALUES\n")
            rows = balances[i:i + batch]
            for j, b in enumerate(rows):
                f.write("  (" + ", ".join(q(b[k]) for k in bcols) + (")" if j == len(rows) - 1 else "),") + "\n")
            f.write("ON CONFLICT (legacy_user_id) DO NOTHING;\n")
        f.write("COMMIT;\n")


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--users", required=True)
    ap.add_argument("--apps", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--roles", default="", help="comma list of old role_type values to keep (default: all)")
    args = ap.parse_args()

    users = parse_dump(open(args.users, encoding="utf-8", errors="replace").read()).get("users", [])
    apps = parse_dump(open(args.apps, encoding="utf-8", errors="replace").read()).get("role_applications", [])
    only = {r.strip().lower() for r in args.roles.split(",") if r.strip()} or None

    claims, dropped = build_claims(users, apps, only)
    roles = {c["legacy_role"] for c in claims}
    balances = build_balances(users, claims)
    write_sql(args.out, claims, roles, balances)

    print(f"users {len(users)}  applications {len(apps)}  claims {len(claims)}")
    print(f"balances {len(balances)}  coins {sum(b['coins'] for b in balances)}  beans {sum(b['beans'] for b in balances)}")
    for role, n in sorted(collections.Counter(c["legacy_role"] for c in claims).items()):
        st = collections.Counter(c["legacy_status"] for c in claims if c["legacy_role"] == role)
        print(f"  {role:<14} {n:>5}  " + "  ".join(f"{k}={v}" for k, v in sorted(st.items())))
    unresolved = [c for c in claims if c["_parent_code"] and c["legacy_parent_user_id"] is None]
    print(f"unresolved parent codes: {len(unresolved)}")
    if dropped:
        print("dropped: " + ", ".join(f"{k}={v}" for k, v in sorted(dropped.items())))
    return 0


if __name__ == "__main__":
    sys.exit(main())
