package gifting

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	gstore "xani.dev/identity/internal/gifting/store"
	idstore "xani.dev/identity/internal/store"
)

// StoreRelations implements RelationProvider and BriefProvider over the
// identity store: memberships + closure table for chains, blocks, briefs,
// lifetime totals. It is the only place gifting reads organisation data.
type StoreRelations struct {
	St       *idstore.Store
	GSt      *gstore.Store
	Settings Settings
	// RoleIDBySlug resolves gift.platform_fallback to a role id (refdata).
	RoleIDBySlug func(slug string) (int16, bool)

	flight     singleflight.Group
	platform   atomic.Int64
	platformAt atomic.Int64
}

const platformTTL = 5 * time.Minute

// Facts loads both parties: live memberships, the chain of the membership
// chosen for distribution (the one with a parent, deepest, lowest id),
// lifetime totals and account age.
func (r *StoreRelations) Facts(ctx context.Context, ids []int64, chainDepth int) (map[int64]Party, error) {
	out := make(map[int64]Party, len(ids))
	totals, err := r.St.GiftTotalsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	created := map[int64]time.Time{}
	if r.GSt != nil {
		if c, err := r.GSt.UserCreated(ctx, ids); err == nil {
			created = c
		}
	}
	for _, id := range ids {
		p := Party{ID: id, CreatedAt: created[id]}
		if t, ok := totals[id]; ok {
			p.SentCoins, p.ReceivedCoins = t.SentCoins, t.ReceivedCoins
		}
		ms, err := r.St.ListUserMemberships(ctx, id, true)
		if err != nil {
			return nil, err
		}
		var chosen *idstore.MembershipRow
		for i := range ms {
			m := &ms[i]
			if m.Status != idstore.MembershipActive {
				continue
			}
			p.Roles = appendRole(p.Roles, m.RoleID)
			if chosen == nil ||
				(m.ParentID > 0 && chosen.ParentID == 0) ||
				(boolEq(m.ParentID > 0, chosen.ParentID > 0) && (m.Depth > chosen.Depth || (m.Depth == chosen.Depth && m.ID < chosen.ID))) {
				chosen = m
			}
		}
		if chosen != nil {
			p.PrimaryRole, p.MembershipID = chosen.RoleID, chosen.ID
			if chainDepth > 0 && chosen.ParentID > 0 {
				up, err := r.St.ListUpline(ctx, chosen.ID)
				if err != nil {
					return nil, err
				}
				for _, u := range up {
					if u.Status != idstore.MembershipActive {
						continue
					}
					p.Chain = append(p.Chain, ChainNode{UserID: u.UserID, RoleID: u.RoleID, MembershipID: u.ID, Depth: int(u.TreeDepth)})
					if len(p.Chain) >= chainDepth {
						break
					}
				}
			}
		}
		out[id] = p
	}
	return out, nil
}

func boolEq(a, b bool) bool { return a == b }

func appendRole(roles []int16, r int16) []int16 {
	for _, x := range roles {
		if x == r {
			return roles
		}
	}
	return append(roles, r)
}

// Blocked delegates to the chat block table.
func (r *StoreRelations) Blocked(ctx context.Context, receiver, sender int64) (bool, error) {
	return r.St.Blocked(ctx, receiver, sender)
}

// PlatformAccount: settings override (gifts.platform_user_id), else the
// first holder of the fallback role, cached per process.
func (r *StoreRelations) PlatformAccount(ctx context.Context) int64 {
	if r.Settings != nil {
		if v := strings.TrimSpace(r.Settings.String(KeyPlatformUserID, "")); v != "" {
			if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
				return id
			}
		}
		if id := r.Settings.Int(KeyPlatformUserID, 0); id > 0 {
			return int64(id)
		}
	}
	now := time.Now().UnixMilli()
	if id := r.platform.Load(); id > 0 && now-r.platformAt.Load() < platformTTL.Milliseconds() {
		return id
	}
	v, err, _ := r.flight.Do("platform", func() (any, error) {
		slug := "administrator"
		if r.Settings != nil {
			slug = r.Settings.String(KeyPlatformFallback, slug)
		}
		id, err := r.St.FirstUserWithRole(ctx, slug)
		if err != nil {
			return int64(0), err
		}
		r.platform.Store(id)
		r.platformAt.Store(time.Now().UnixMilli())
		return id, nil
	})
	if err != nil {
		return r.platform.Load()
	}
	return v.(int64)
}

// Briefs resolves people for rows.
func (r *StoreRelations) Briefs(ctx context.Context, ids []int64) (map[int64]Brief, error) {
	m, err := r.St.GetUserBriefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]Brief, len(m))
	for id, b := range m {
		out[id] = Brief{ID: id64(id), Username: b.Username, FullName: b.FullName, AvatarURL: b.AvatarURL}
	}
	return out, nil
}
