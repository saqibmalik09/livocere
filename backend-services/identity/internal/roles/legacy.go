package roles

import (
	"context"
	"encoding/json"
	"strings"

	"xani.dev/identity/internal/store"
)

// Legacy import surface. internal/legacyroles carries role holders of the
// previous app into this one; it needs exactly two things from the engine
// and nothing else: the parent–child placement rule, and a way to open an
// ordinary pending request so the upline approves it through the normal
// Approvals flow.

// LegacyIdemPrefix marks requests opened by the legacy import. Everything
// about them is a regular application except the face check: the old app
// vouched for these members, and an imported member whose role requires a
// verified face would otherwise be impossible to approve.
const LegacyIdemPrefix = "legacy:"

func isLegacyRequest(r store.RoleRequest) bool {
	return strings.HasPrefix(r.IdempotencyKey, LegacyIdemPrefix)
}

// PlacementAllowed reports whether a `role` membership may sit directly
// under a `parentRole` membership (nil = top of the tree). Same rule the
// engine applies at open and at approval.
func (s *Service) PlacementAllowed(role store.Role, parentRole *store.Role) error {
	return placementAllowed(role, parentRole, s.roleTitle)
}

// OpenLegacyPlacement opens a pending apply-kind request for subjectID in
// roleID under parentID (0 = top), on the subject's own behalf. The role's
// application form and face gate are skipped by construction; every other
// guard (active role, active user, allowed placement, already a member,
// blocked, one open request per person+role) runs as usual, and the upline
// gets the same "Approval needed" notice as for any application.
func (s *Service) OpenLegacyPlacement(ctx context.Context, subjectID int64, roleID int16, parentID int64, idem, note string) (RequestView, error) {
	role, ok := s.ref.RoleByID(roleID)
	if !ok {
		return RequestView{}, errNoRole
	}
	if !strings.HasPrefix(idem, LegacyIdemPrefix) {
		idem = LegacyIdemPrefix + idem
	}
	return s.openPlacement(ctx, Actor{UserID: subjectID}, placement{
		kind: store.RequestApply, subjectID: subjectID, role: role, parentID: parentID,
		note: note, form: json.RawMessage(`{}`), idem: idem,
	})
}
