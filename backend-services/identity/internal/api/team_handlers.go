package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Management panel: anyone holding a non-default role sees their downline
// counts and gift sending/receiving. Commission is a separate product and
// is not read or written here.

func (h *handlers) teamReady(w http.ResponseWriter) bool {
	if h.store == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Team is not available."))
		return false
	}
	return true
}

func teamWindow(r *http.Request) (kind, from, to string) {
	return store.TeamPeriodWindow(r.URL.Query().Get("period"), time.Now())
}

type teamOverviewJSON struct {
	Eligible         bool                  `json:"eligible"`
	Period           string                `json:"period"`
	From             string                `json:"from"`
	To               string                `json:"to"`
	People           int64                 `json:"people"`
	SentCoins        int64                 `json:"sent_coins"`
	ReceivedDiamonds int64                 `json:"received_diamonds"`
	Roles            []store.TeamRoleTotal `json:"roles"`
}

// myTeam: GET /v1/me/team?period=today|week|month
// probe=1 is the drawer gate: EXISTS only, no downline walk.
func (h *handlers) myTeam(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.teamReady(w) {
		return
	}
	if strings.TrimSpace(r.URL.Query().Get("probe")) == "1" {
		ok, err := h.store.HasTeamSeat(r.Context(), p.UserID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, "OK", teamOverviewJSON{Eligible: ok, Roles: []store.TeamRoleTotal{}})
		return
	}
	ok, err := h.store.HasTeamSeat(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	kind, from, to := teamWindow(r)
	out := teamOverviewJSON{
		Eligible: ok,
		Period:   kind,
		From:     from,
		To:       to,
		Roles:    []store.TeamRoleTotal{},
	}
	if !ok {
		httpx.WriteJSON(w, http.StatusOK, "OK", out)
		return
	}
	rows, err := h.store.TeamOverview(r.Context(), p.UserID, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	byID := make(map[int16]store.TeamRoleTotal, len(rows))
	for _, row := range rows {
		if row.RoleID == 0 {
			out.People = row.People
			out.SentCoins = row.SentCoins
			out.ReceivedDiamonds = row.ReceivedDiamonds
			continue
		}
		byID[row.RoleID] = row
	}
	creatable, err := h.store.TeamCreatableRoles(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	roles := make([]store.TeamRoleTotal, 0, len(creatable)+len(byID))
	seen := make(map[int16]struct{}, len(creatable)+len(byID))
	for _, c := range creatable {
		if got, ok := byID[c.RoleID]; ok {
			got.Creatable = true
			roles = append(roles, got)
		} else {
			roles = append(roles, c)
		}
		seen[c.RoleID] = struct{}{}
	}
	for _, row := range rows {
		if row.RoleID == 0 {
			continue
		}
		if _, dup := seen[row.RoleID]; dup {
			continue
		}
		roles = append(roles, row)
	}
	out.Roles = roles
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

type teamMembersJSON struct {
	Period     string             `json:"period"`
	From       string             `json:"from"`
	To         string             `json:"to"`
	RoleID     int16              `json:"role_id"`
	Items      []store.TeamMember `json:"items"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

// myTeamMembers: GET /v1/me/team/roles/{id}/members?period=&cursor=&limit=
// id 0 = every downline role.
func (h *handlers) myTeamMembers(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.teamReady(w) {
		return
	}
	ok, err := h.store.HasTeamSeat(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !ok {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You do not have a team."))
		return
	}
	roleID64, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 16)
	if err != nil || roleID64 < 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_role", "role is required."))
		return
	}
	beforeID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("cursor")), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	kind, from, to := teamWindow(r)
	items, err := h.store.TeamMembers(r.Context(), p.UserID, int16(roleID64), from, to, beforeID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []store.TeamMember{}
	}
	pageLimit := limit
	if pageLimit <= 0 || pageLimit > 50 {
		pageLimit = 30
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", teamMembersJSON{
		Period:     kind,
		From:       from,
		To:         to,
		RoleID:     int16(roleID64),
		Items:      items,
		NextCursor: store.TeamMemberCursor(items, pageLimit),
	})
}

type teamMemberJSON struct {
	Period           string               `json:"period"`
	From             string               `json:"from"`
	To               string               `json:"to"`
	Member           store.TeamMember     `json:"member"`
	SentCoins        int64                `json:"sent_coins"`
	ReceivedDiamonds int64                `json:"received_diamonds"`
	Days             []store.TeamDayTotal `json:"days"`
}

// myTeamMember: GET /v1/me/team/members/{id}?period=
func (h *handlers) myTeamMember(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.teamReady(w) {
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "member is required."))
		return
	}
	member, err := h.store.TeamMemberInDownline(r.Context(), p.UserID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	kind, from, to := teamWindow(r)
	days, err := h.store.TeamMemberDays(r.Context(), member.UserID, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if days == nil {
		days = []store.TeamDayTotal{}
	}
	var sent, recv int64
	for _, d := range days {
		sent += d.SentCoins
		recv += d.ReceivedDiamonds
	}
	member.SentCoins = sent
	member.ReceivedDiamonds = recv
	httpx.WriteJSON(w, http.StatusOK, "OK", teamMemberJSON{
		Period:           kind,
		From:             from,
		To:               to,
		Member:           member,
		SentCoins:        sent,
		ReceivedDiamonds: recv,
		Days:             days,
	})
}
