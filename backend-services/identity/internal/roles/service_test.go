package roles

import (
	"errors"
	"testing"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

func code(err error) string {
	var he *httpx.Error
	if errors.As(err, &he) {
		return he.Code
	}
	if err == nil {
		return ""
	}
	return "?"
}

func TestPlacementAllowed(t *testing.T) {
	admin := store.Role{ID: 9, Title: "Admin"}
	agencyParent := int16(9)
	agency := store.Role{ID: 4, Title: "Agency", ParentRoleID: &agencyParent, ReferralTargets: []int16{2}}
	hostParent := int16(4)
	host := store.Role{ID: 2, Title: "Host", ParentRoleID: &hostParent}
	sameOK := store.Role{ID: 20, Title: "Team lead", AllowSameRoleChild: true}
	freelancer := store.Role{ID: 21, Title: "Freelancer"}
	countryHead := store.Role{ID: 7, Title: "Country Head"}
	// Moderator reports to Country Head (declared) and Admin (second upline).
	modParent := int16(7)
	moderator := store.Role{ID: 30, Title: "Moderator", ParentRoleID: &modParent, UplineRoleIDs: []int16{7, 9}}

	cases := []struct {
		name   string
		role   store.Role
		parent *store.Role
		want   string
	}{
		{"top-level role with no parent requirement", freelancer, nil, ""},
		{"role requiring an upline cannot sit at the top", host, nil, "upline_required"},
		{"declared parent role", host, &agency, ""},
		{"parent's child list", host, &agency, ""},
		{"agency under admin (declared parent)", agency, &admin, ""},
		{"host directly under admin is not allowed", host, &admin, "placement_forbidden"},
		{"same role child forbidden by default", agency, &agency, "same_role_child_forbidden"},
		{"same role child allowed by flag", sameOK, &sameOK, ""},
		{"multi-upline: declared parent", moderator, &countryHead, ""},
		{"multi-upline: second upline role", moderator, &admin, ""},
		{"multi-upline: unrelated role still forbidden", moderator, &agency, "placement_forbidden"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := code(placementAllowed(tc.role, tc.parent, nil)); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestNextCursorMirrorsStorePaging(t *testing.T) {
	ids := func(n int) []int64 {
		out := make([]int64, n)
		for i := range out {
			out[i] = int64(1000 - i)
		}
		return out
	}
	id := func(v int64) int64 { return v }
	if c := nextCursor(ids(50), 0, id); c != "951" {
		t.Fatalf("default limit full page: %q", c)
	}
	if c := nextCursor(ids(20), 0, id); c != "" {
		t.Fatalf("short page must end paging: %q", c)
	}
	if c := nextCursor(ids(10), 10, id); c != "991" {
		t.Fatalf("explicit limit: %q", c)
	}
	if c := nextCursor(ids(50), 500, id); c != "951" {
		t.Fatalf("oversized limit clamps to 50: %q", c)
	}
	if parseCursor("991") != 991 || parseCursor("") != 0 || parseCursor("x") != 0 {
		t.Fatal("parseCursor")
	}
}

func TestValidatePolicy(t *testing.T) {
	var p store.RolePolicy
	if err := validatePolicy(&p); err != nil || p.Approval.Mode != "parent" {
		t.Fatalf("empty mode defaults to parent: %v %+v", err, p)
	}
	p.Approval.Mode = "platform"
	if err := validatePolicy(&p); err != nil {
		t.Fatal(err)
	}
	p.Approval.Mode = "anyone"
	if code(validatePolicy(&p)) != "invalid_policy" {
		t.Fatal("unknown mode must be rejected")
	}
	d := defaultPolicy(true)
	if d.Approval.Mode != "parent" || !d.Recruitment.ReferralApply || d.Recruitment.SelfApply {
		t.Fatalf("default policy: %+v", d)
	}
	if defaultPolicy(false).Approval.Mode != "platform" {
		t.Fatal("top-level roles are platform approved")
	}
}

func TestRequestMessagesAndLabels(t *testing.T) {
	for k := int16(1); k <= 5; k++ {
		if kindLabels[k] == "" {
			t.Fatalf("kind %d has no label", k)
		}
	}
	for s := int16(1); s <= 6; s++ {
		if statusLabels[s] == "" {
			t.Fatalf("status %d has no label", s)
		}
	}
	if capitalize("assign") != "Assign" || capitalize("") != "" {
		t.Fatal("capitalize")
	}
	if len(push160("x")) != 1 {
		t.Fatal("push160 short")
	}
}
