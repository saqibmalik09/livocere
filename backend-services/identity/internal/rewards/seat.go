package rewards

import (
	"context"
	"time"

	"xani.dev/identity/internal/livetime"
)

// cohostOnly is true when the version pays cohost seat and never host.
func cohostOnly(v *Policy) bool {
	if v == nil || len(v.EligibleRoles) == 0 {
		return false
	}
	hasCohost, hasHost := false, false
	for _, r := range v.EligibleRoles {
		switch r {
		case RoleCohost:
			hasCohost = true
		case RoleHost:
			hasHost = true
		}
	}
	return hasCohost && !hasHost
}

// hostPaying is true when the version can pay the host seat.
func hostPaying(v *Policy) bool {
	return v != nil && v.roleAllowed(RoleHost)
}

// seatGateReason returns HOST_SEAT_PRIORITY when a cohost-only campaign would
// otherwise pay while the user is live as host. Peer host-limit (optional
// PEER_HOST_LIMIT_OPEN condition) is judged in the condition tree so the HUD
// shows the tick. Empty string = no seat gate.
func (s *Service) seatGateReason(_ context.Context, v *Policy, _ int64, role int16, live bool, _ time.Time) (string, error) {
	if v == nil || !cohostOnly(v) {
		return "", nil
	}
	if live && role == RoleHost {
		return ReasonHostSeatPriority, nil
	}
	return "", nil
}

// hostRewardLimitReachedForUser reports whether any active host-paying
// campaign for this user has already hit its day or total cap.
func (s *Service) hostRewardLimitReachedForUser(ctx context.Context, userID int64, at time.Time) (bool, error) {
	if userID == 0 {
		return false, nil
	}
	progs, err := s.st.RewardProgressForUser(ctx, userID)
	if err != nil {
		return false, err
	}
	type row struct {
		TotalCount int
		DayCount   int
		DayKey     *time.Time
	}
	byCamp := map[int64][]row{}
	for _, p := range progs {
		byCamp[p.CampaignID] = append(byCamp[p.CampaignID], row{
			TotalCount: p.TotalCount, DayCount: p.DayCount, DayKey: p.DayKey,
		})
	}
	cal := s.Calendar()
	today := cal.DayOf(at)
	for _, cid := range s.set.ActiveCampaigns(at) {
		p := s.set.Current(cid, at)
		if p == nil || !hostPaying(p) || cohostOnly(p) {
			continue
		}
		for _, prog := range byCamp[cid] {
			if p.MaxTotal > 0 && prog.TotalCount >= p.MaxTotal {
				return true, nil
			}
			if p.MaxPerDay > 0 && prog.DayKey != nil && livetime.DayFromDate(*prog.DayKey) == today && prog.DayCount >= p.MaxPerDay {
				return true, nil
			}
			if p.HasLadder() && p.RewardMode == RewardRepeating && prog.DayKey != nil && livetime.DayFromDate(*prog.DayKey) == today && prog.DayCount > 0 {
				minCap := 0
				for _, t := range p.weeklyTiers {
					if t.MaxHoursPerDay > 0 && (minCap == 0 || t.MaxHoursPerDay < minCap) {
						minCap = t.MaxHoursPerDay
					}
				}
				if p.newHost != nil && p.newHost.MaxHoursPerDay > 0 && (minCap == 0 || p.newHost.MaxHoursPerDay < minCap) {
					minCap = p.newHost.MaxHoursPerDay
				}
				if minCap > 0 && prog.DayCount >= minCap {
					return true, nil
				}
			}
		}
	}
	return false, nil
}
