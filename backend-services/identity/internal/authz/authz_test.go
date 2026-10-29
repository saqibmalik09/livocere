package authz

import (
	"testing"

	"xani.dev/identity/internal/refdata"
	"xani.dev/identity/internal/store"
)

const (
	permView     int16 = 110
	permApprove  int16 = 131
	permDelegate int16 = 116
)

func testRef() *refdata.Cache {
	perms := []store.Permission{
		{ID: permView, Slug: "memberships.view"},
		{ID: permApprove, Slug: "requests.approve"},
		{ID: permDelegate, Slug: "memberships.delegate"},
	}
	roles := []store.Role{
		{ID: 4, Slug: "agency", Title: "Agency", Code: "ROLE-000004"},
		{ID: 10, Slug: "administrator", Title: "Administrator", Code: "ROLE-000010"},
	}
	return refdata.NewStatic(perms, roles)
}

func grants(ref *refdata.Cache, ms ...MembershipGrant) *Grants {
	return &Grants{
		UserID: 1, Memberships: ms, ref: ref,
		globalAllow: map[int16]struct{}{}, globalDeny: map[int16]struct{}{},
		scopeAllow: map[scopeKey]map[int16]struct{}{}, scopeDeny: map[scopeKey]map[int16]struct{}{},
	}
}

func TestReachForGroupsMembershipsByReach(t *testing.T) {
	ref := testRef()
	g := grants(ref,
		MembershipGrant{ID: 100, RoleID: 4, RoleSlug: "agency", reach: map[int16]int16{permView: store.ReachDescendants}},
		MembershipGrant{ID: 200, RoleID: 4, RoleSlug: "agency", reach: map[int16]int16{permView: store.ReachDirect}},
		MembershipGrant{ID: 300, RoleID: 4, RoleSlug: "agency", reach: map[int16]int16{permApprove: store.ReachSelf}},
	)
	rs := g.ReachFor("memberships.view")
	if rs.Platform {
		t.Fatal("no platform reach expected")
	}
	if len(rs.Descendants) != 1 || rs.Descendants[0] != 100 {
		t.Fatalf("descendants = %v", rs.Descendants)
	}
	if len(rs.Direct) != 1 || rs.Direct[0] != 200 {
		t.Fatalf("direct = %v", rs.Direct)
	}
	if roots := rs.TreeRoots(); len(roots) != 2 {
		t.Fatalf("tree roots = %v", roots)
	}
	if !g.HasAny("memberships.view") || !g.HasAny("requests.approve") || g.HasAny("memberships.delegate") {
		t.Fatal("HasAny mismatch")
	}
	if g.Platform("memberships.view") {
		t.Fatal("membership reach must not become platform authority")
	}
}

func TestReachPlatformThroughMembershipIsGlobal(t *testing.T) {
	ref := testRef()
	g := grants(ref, MembershipGrant{ID: 1, RoleID: 10, RoleSlug: "administrator", reach: map[int16]int16{permView: store.ReachPlatform}})
	// resolve() also writes globalAllow for reach 4; mirror that here.
	g.globalAllow[permView] = struct{}{}
	if !g.Platform("memberships.view") || !g.ReachFor("memberships.view").Platform {
		t.Fatal("reach 4 must be platform-wide")
	}
}

func TestDenyBeatsEveryReach(t *testing.T) {
	ref := testRef()
	g := grants(ref, MembershipGrant{ID: 1, RoleID: 10, RoleSlug: "administrator", reach: map[int16]int16{permView: store.ReachPlatform}})
	g.globalAllow[permView] = struct{}{}
	g.globalDeny[permView] = struct{}{}
	if g.Platform("memberships.view") || g.HasAny("memberships.view") || !g.ReachFor("memberships.view").Empty() {
		t.Fatal("explicit deny must win")
	}
	ctxs := g.Contexts()
	if len(ctxs) != 1 || len(ctxs[0].Permissions) != 0 {
		t.Fatalf("denied permission leaked into context: %+v", ctxs)
	}
}

func TestUnknownSlugFailsClosed(t *testing.T) {
	g := grants(testRef(), MembershipGrant{ID: 1, reach: map[int16]int16{permView: store.ReachPlatform}})
	g.globalAllow[permView] = struct{}{}
	if g.Platform("memberships.veiw") || g.HasAny("nope") || !g.ReachFor("nope").Empty() {
		t.Fatal("typo must not grant")
	}
}

func TestContextsCarryRoleIdentity(t *testing.T) {
	g := grants(testRef(), MembershipGrant{ID: 7, ParentID: 3, RootID: 1, RoleID: 4, RoleSlug: "agency",
		reach: map[int16]int16{permView: store.ReachDescendants, permApprove: store.ReachDirect}})
	ctxs := g.Contexts()
	if len(ctxs) != 1 {
		t.Fatalf("contexts = %d", len(ctxs))
	}
	c := ctxs[0]
	if c.MembershipID != 7 || c.ParentID != 3 || c.RootID != 1 || c.RoleCode != "ROLE-000004" || c.RoleTitle != "Agency" {
		t.Fatalf("context identity wrong: %+v", c)
	}
	if len(c.Permissions) != 2 || c.Permissions[0].Slug != "memberships.view" || c.Permissions[0].Reach != store.ReachDescendants {
		t.Fatalf("permissions wrong: %+v", c.Permissions)
	}
}

func ownerGrant() []store.Grant {
	return []store.Grant{{RoleID: store.RoleAdministrator, ScopeType: store.ScopeGlobal, MembershipID: 1}}
}

func TestAdministratorHoldsEveryPermission(t *testing.T) {
	// Role definition carries one permission; the owner must still hold the
	// whole catalog, including slugs no migration attached to role 10.
	g := grants(testRef(), MembershipGrant{ID: 1, RoleID: store.RoleAdministrator, RoleSlug: "administrator",
		reach: map[int16]int16{permView: store.ReachPlatform}})
	g.globalAllow[permView] = struct{}{}

	expandPlatformAdministrator(g, ownerGrant())

	for _, slug := range []string{"memberships.view", "requests.approve", "memberships.delegate"} {
		if !g.Platform(slug) {
			t.Fatalf("administrator must hold %s platform-wide", slug)
		}
	}
	m, ok := g.Membership(1)
	if !ok || m.Reach(permApprove) != store.ReachPlatform {
		t.Fatalf("membership reach not expanded: %+v", m)
	}
}

func TestAdministratorExpansionSkipsOtherRoles(t *testing.T) {
	g := grants(testRef(), MembershipGrant{ID: 1, RoleID: 4, RoleSlug: "agency",
		reach: map[int16]int16{permView: store.ReachDescendants}})

	expandPlatformAdministrator(g, []store.Grant{{RoleID: 4, ScopeType: store.ScopeGlobal, MembershipID: 1}})

	if g.Platform("requests.approve") || g.HasAny("memberships.delegate") {
		t.Fatal("a non-owner role must not receive the catalog")
	}
}

func TestAdministratorExpansionRespectsDirectDeny(t *testing.T) {
	g := grants(testRef(), MembershipGrant{ID: 1, RoleID: store.RoleAdministrator, RoleSlug: "administrator",
		reach: map[int16]int16{}})
	g.globalDeny[permView] = struct{}{}

	expandPlatformAdministrator(g, ownerGrant())

	if g.Platform("memberships.view") || g.HasAny("memberships.view") {
		t.Fatal("a direct deny must still beat the owner expansion")
	}
	if !g.Platform("requests.approve") {
		t.Fatal("the rest of the catalog must stay granted")
	}
}

func TestNilGrantsDenyEverything(t *testing.T) {
	var g *Grants
	if g.HasAny("memberships.view") || g.Platform("memberships.view") || !g.ReachFor("memberships.view").Empty() {
		t.Fatal("nil grants must deny")
	}
	if len(g.Contexts()) != 0 || len(g.MembershipIDs()) != 0 {
		t.Fatal("nil grants must be empty")
	}
}
