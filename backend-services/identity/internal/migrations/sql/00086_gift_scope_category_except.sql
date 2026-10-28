-- +goose Up

-- New policy scope "category_except": the policy applies everywhere except
-- one category (and its sub-categories). Used by distribution ("where the
-- value goes") policies only — the API rejects it for eligibility and
-- random_reward, so those kinds behave exactly as before. Expand-only: the
-- CHECK only grows; every existing row still satisfies it, and no gift
-- changes until an operator activates a policy with the new scope.

ALTER TABLE gifting.policies DROP CONSTRAINT IF EXISTS policies_scope_kind_check;
ALTER TABLE gifting.policies ADD CONSTRAINT policies_scope_kind_check
    CHECK (scope_kind IN ('global', 'category', 'gift', 'category_except'));

-- +goose Down

-- Down only restores the old CHECK when no row uses the new scope; retire
-- such policies first. Never deletes data.
ALTER TABLE gifting.policies DROP CONSTRAINT IF EXISTS policies_scope_kind_check;
ALTER TABLE gifting.policies ADD CONSTRAINT policies_scope_kind_check
    CHECK (scope_kind IN ('global', 'category', 'gift'));
