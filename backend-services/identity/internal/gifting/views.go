package gifting

import (
	"context"
	"strings"
	"time"

	gstore "xani.dev/identity/internal/gifting/store"
)

// Brief is the small profile every list row carries.
type Brief struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

// BriefProvider resolves people for list rows (identity store).
type BriefProvider interface {
	Briefs(ctx context.Context, ids []int64) (map[int64]Brief, error)
}

// SetBriefs installs the people resolver (optional; rows carry ids only
// without it).
func (s *Service) SetBriefs(b BriefProvider) { s.briefs = b }

// Period is a statement window.
type Period struct {
	Kind string    // live · today · week · month · range
	From time.Time // for range
	To   time.Time
}

// ResolvePeriod turns kind + optional dates into [from, to] business days.
func (s *Service) ResolvePeriod(kind, from, to string) Period {
	now := time.Now()
	day := s.day(now)
	p := Period{Kind: strings.ToLower(strings.TrimSpace(kind))}
	switch p.Kind {
	case "week":
		wd := int(day.Weekday())
		if wd == 0 {
			wd = 7
		}
		p.From, p.To = day.AddDate(0, 0, -(wd-1)), day
	case "month":
		p.From, p.To = time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC), day
	case "range":
		f, err1 := time.Parse("2006-01-02", strings.TrimSpace(from))
		t, err2 := time.Parse("2006-01-02", strings.TrimSpace(to))
		if err1 != nil {
			f = day
		}
		if err2 != nil {
			t = day
		}
		if t.Before(f) {
			f, t = t, f
		}
		if t.Sub(f) > gstore.MaxRangeDays*24*time.Hour {
			f = t.AddDate(0, 0, -gstore.MaxRangeDays)
		}
		p.From, p.To = f, t
	case "live":
		p.From, p.To = day, day
	default:
		p.Kind = "today"
		p.From, p.To = day, day
	}
	return p
}

// GiftRow is one gift in a statement.
type GiftRow struct {
	ID             string `json:"id"`
	Sender         Brief  `json:"sender"`
	Receiver       Brief  `json:"receiver"`
	GiftID         string `json:"gift_id"`
	GiftTitle      string `json:"gift_title"`
	ListingURL     string `json:"listing_url,omitempty"`
	UnitCoins      int64  `json:"unit_coins"`
	Count          int    `json:"count"`
	Coins          int64  `json:"coins"`
	Diamonds       int64  `json:"diamonds"`
	Cashback       int64  `json:"cashback_coins,omitempty"`
	RandomWinCoins int64  `json:"random_win_coins,omitempty"`
	Lucky          bool   `json:"lucky,omitempty"`
	Combo          int    `json:"combo"`
	RoomID         string `json:"room_id,omitempty"`
	Status         int16  `json:"status"`
	AtMs           int64  `json:"at_ms"`
	At             string `json:"at"`
}

// PeerRow is one counterpart in a ranking.
type PeerRow struct {
	Peer       Brief  `json:"peer"`
	Coins      int64  `json:"coins"`
	Diamonds   int64  `json:"diamonds"`
	Count      int64  `json:"count"`
	LastAtMs   int64  `json:"last_at_ms"`
	LastGiftID string `json:"last_gift_id,omitempty"`
	ListingURL string `json:"listing_url,omitempty"`
	Rank       int    `json:"rank"`
}

// Statement is one direction's view for a period: totals, ranking, list.
type Statement struct {
	Period     string        `json:"period"`
	From       string        `json:"from"`
	To         string        `json:"to"`
	Totals     gstore.Totals `json:"totals"`
	Peers      []PeerRow     `json:"peers"`
	Gifts      []GiftRow     `json:"gifts"`
	NextCursor string        `json:"next_cursor,omitempty"`
	Sort       string        `json:"sort"`
}

// Received is a person's incoming gifts for a period. sort: top (by
// diamonds) | latest. roomID > 0 with period live = this live only.
func (s *Service) Received(ctx context.Context, userID int64, p Period, roomID int64, sort, cursor string, limit int) (Statement, error) {
	return s.statement(ctx, userID, DirReceived, p, roomID, sort, cursor, limit)
}

// Sent is a person's outgoing gifts for a period.
func (s *Service) Sent(ctx context.Context, userID int64, p Period, roomID int64, sort, cursor string, limit int) (Statement, error) {
	return s.statement(ctx, userID, DirSent, p, roomID, sort, cursor, limit)
}

// RoomDiamonds is the credited-diamonds total for one room — the broadcast
// service's 💎 counter seed when it adopts an open room after a restart.
func (s *Service) RoomDiamonds(ctx context.Context, roomID int64) (int64, error) {
	return s.st.RoomDiamonds(ctx, roomID)
}

func (s *Service) statement(ctx context.Context, userID int64, dir int16, p Period, roomID int64, sort, cursor string, limit int) (Statement, error) {
	if sort != "latest" {
		sort = "top"
	}
	out := Statement{Period: p.Kind, From: p.From.Format("2006-01-02"), To: p.To.Format("2006-01-02"), Sort: sort,
		Peers: []PeerRow{}, Gifts: []GiftRow{}}
	var peers []gstore.PeerTotals
	var err error
	if p.Kind == "live" && roomID > 0 && dir == DirReceived {
		peers, out.Totals, err = s.st.RoomTop(ctx, roomID, userID, sort, 50)
		if err != nil {
			return out, err
		}
	} else {
		out.Totals, err = s.st.UserTotals(ctx, userID, dir, p.From, p.To)
		if err != nil {
			return out, err
		}
		peers, err = s.st.TopPeers(ctx, userID, dir, p.From, p.To, sort, 50)
		if err != nil {
			return out, err
		}
	}
	// Facts list: time range from the period (business days → wall clock
	// window with a day of slack on each side; the day column filters).
	ff := gstore.FactFilter{From: p.From.Add(-24 * time.Hour), To: p.To.Add(48 * time.Hour), Cursor: gstore.ParseCursor(cursor), Limit: limit}
	if dir == DirReceived {
		ff.ReceiverID = userID
	} else {
		ff.SenderID = userID
	}
	if p.Kind == "live" && roomID > 0 {
		ff.RoomID = roomID
	}
	facts, next, err := s.st.ListFacts(ctx, ff)
	if err != nil {
		return out, err
	}
	out.NextCursor = next.String()

	ids := make([]int64, 0, len(peers)+2*len(facts))
	for _, pr := range peers {
		ids = append(ids, pr.PeerID)
	}
	for _, f := range facts {
		ids = append(ids, f.SenderID, f.ReceiverID)
	}
	briefs := s.briefsOf(ctx, ids)
	for i, pr := range peers {
		out.Peers = append(out.Peers, PeerRow{Peer: briefs[pr.PeerID], Coins: pr.Coins, Diamonds: pr.Diamonds, Count: pr.Count,
			LastAtMs: pr.LastAt.UnixMilli(), LastGiftID: optID(pr.LastGiftID), ListingURL: s.listingURL(ctx, pr.LastGiftID), Rank: i + 1})
	}
	for _, f := range facts {
		if !f.Day.Before(p.From) && !f.Day.After(p.To) {
			out.Gifts = append(out.Gifts, s.giftRow(ctx, f, briefs))
		}
	}
	return out, nil
}

func (s *Service) giftRow(ctx context.Context, f gstore.Fact, briefs map[int64]Brief) GiftRow {
	return GiftRow{
		ID: id64(f.ID), Sender: briefs[f.SenderID], Receiver: briefs[f.ReceiverID], GiftID: id64(f.GiftID), GiftTitle: f.GiftTitle,
		ListingURL: s.listingURL(ctx, f.GiftID), UnitCoins: f.UnitCoins, Count: f.Count, Coins: f.TotalCoins, Diamonds: f.ReceiverDiamonds,
		Cashback: f.CashbackCoins, RandomWinCoins: f.RandomWinCoins, Lucky: s.giftLucky(f.GiftID),
		Combo: f.Combo, RoomID: optID(f.RoomID), Status: f.Status,
		AtMs: f.CreatedAt.UnixMilli(), At: f.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *Service) giftLucky(giftID int64) bool {
	if giftID <= 0 {
		return false
	}
	rs := s.rules.cur.Load()
	if rs == nil || rs.cat == nil {
		return false
	}
	g, ok := rs.cat.gifts[giftID]
	if !ok {
		return false
	}
	for _, cid := range g.CategoryIDs {
		if rs.cat.cats[cid].Lucky {
			return true
		}
	}
	return rs.cat.cats[g.CategoryID].Lucky
}

func (s *Service) listingURL(ctx context.Context, giftID int64) string {
	if giftID <= 0 {
		return ""
	}
	rs := s.rules.cur.Load()
	if rs == nil {
		return ""
	}
	return s.mediaURL(rs.cat.gifts[giftID].ListingKey)
}

func (s *Service) briefsOf(ctx context.Context, ids []int64) map[int64]Brief {
	out := make(map[int64]Brief, len(ids))
	uniq := make([]int64, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
			out[id] = Brief{ID: id64(id)}
		}
	}
	if s.briefs == nil || len(uniq) == 0 {
		return out
	}
	m, err := s.briefs.Briefs(ctx, uniq)
	if err != nil {
		logErr("briefs", err)
		return out
	}
	for id, b := range m {
		b.ID = id64(id)
		b.AvatarURL = s.mediaURL(b.AvatarURL)
		out[id] = b
	}
	return out
}

// Summary is the header of a person's gifting: today / week / month both
// ways, from the day projection (six bounded sums).
type Summary struct {
	ReceivedToday gstore.Totals `json:"received_today"`
	ReceivedWeek  gstore.Totals `json:"received_week"`
	ReceivedMonth gstore.Totals `json:"received_month"`
	SentToday     gstore.Totals `json:"sent_today"`
	SentWeek      gstore.Totals `json:"sent_week"`
	SentMonth     gstore.Totals `json:"sent_month"`
	Day           string        `json:"day"`
}

// UserSummary reads the header for one person.
func (s *Service) UserSummary(ctx context.Context, userID int64) (Summary, error) {
	today, week, month := s.ResolvePeriod("today", "", ""), s.ResolvePeriod("week", "", ""), s.ResolvePeriod("month", "", "")
	var out Summary
	var err error
	out.Day = today.From.Format("2006-01-02")
	if out.ReceivedToday, err = s.st.UserTotals(ctx, userID, DirReceived, today.From, today.To); err != nil {
		return out, err
	}
	if out.ReceivedWeek, err = s.st.UserTotals(ctx, userID, DirReceived, week.From, week.To); err != nil {
		return out, err
	}
	if out.ReceivedMonth, err = s.st.UserTotals(ctx, userID, DirReceived, month.From, month.To); err != nil {
		return out, err
	}
	if out.SentToday, err = s.st.UserTotals(ctx, userID, DirSent, today.From, today.To); err != nil {
		return out, err
	}
	if out.SentWeek, err = s.st.UserTotals(ctx, userID, DirSent, week.From, week.To); err != nil {
		return out, err
	}
	if out.SentMonth, err = s.st.UserTotals(ctx, userID, DirSent, month.From, month.To); err != nil {
		return out, err
	}
	return out, nil
}

// Series is the chart behind a statement.
func (s *Service) Series(ctx context.Context, userID int64, dir int16, p Period) ([]gstore.DayTotals, error) {
	rows, err := s.st.UserSeries(ctx, userID, dir, p.From, p.To)
	if rows == nil {
		rows = []gstore.DayTotals{}
	}
	return rows, err
}

// PeerBreakdown is "what did this person send me" for a period.
func (s *Service) PeerBreakdown(ctx context.Context, userID int64, dir int16, peerID int64, p Period) ([]PeerRow, error) {
	rows, err := s.st.PeerGifts(ctx, userID, dir, peerID, p.From, p.To)
	if err != nil {
		return nil, err
	}
	out := make([]PeerRow, 0, len(rows))
	for i, r := range rows {
		out = append(out, PeerRow{Peer: Brief{ID: id64(r.LastGiftID)}, Coins: r.Coins, Diamonds: r.Diamonds, Count: r.Count,
			LastAtMs: r.LastAt.UnixMilli(), LastGiftID: optID(r.LastGiftID), ListingURL: s.listingURL(ctx, r.LastGiftID), Rank: i + 1})
		out[i].Peer = Brief{ID: id64(r.LastGiftID), FullName: s.GiftTitle(r.LastGiftID)}
	}
	return out, nil
}

// Detail is one gift with its money trail.
type Detail struct {
	Gift         GiftRow              `json:"gift"`
	Fact         gstore.Fact          `json:"fact"`
	Allocations  []gstore.Allocation  `json:"allocations"`
	Participants []gstore.Participant `json:"participants"`
	People       map[string]Brief     `json:"people"`
}

// GiftDetail reads one gift, its ledger rows and chain snapshot.
func (s *Service) GiftDetail(ctx context.Context, id int64) (Detail, error) {
	f, err := s.st.FactByID(ctx, id, time.Time{})
	if err != nil {
		return Detail{}, err
	}
	allocs, err := s.st.Allocations(ctx, f.ID, f.CreatedAt)
	if err != nil {
		return Detail{}, err
	}
	parts, err := s.st.Participants(ctx, f.ID, f.CreatedAt)
	if err != nil {
		return Detail{}, err
	}
	ids := []int64{f.SenderID, f.ReceiverID}
	for _, a := range allocs {
		ids = append(ids, a.BeneficiaryID)
	}
	for _, p := range parts {
		ids = append(ids, p.UserID)
	}
	briefs := s.briefsOf(ctx, ids)
	people := make(map[string]Brief, len(briefs))
	for id, b := range briefs {
		people[id64(id)] = b
	}
	if allocs == nil {
		allocs = []gstore.Allocation{}
	}
	if parts == nil {
		parts = []gstore.Participant{}
	}
	return Detail{Gift: s.giftRow(ctx, f, briefs), Fact: f, Allocations: allocs, Participants: parts, People: people}, nil
}

// Records is the admin transactions list.
func (s *Service) Records(ctx context.Context, f gstore.FactFilter) ([]GiftRow, string, error) {
	facts, next, err := s.st.ListFacts(ctx, f)
	if err != nil {
		return nil, "", err
	}
	ids := make([]int64, 0, 2*len(facts))
	for _, x := range facts {
		ids = append(ids, x.SenderID, x.ReceiverID)
	}
	briefs := s.briefsOf(ctx, ids)
	out := make([]GiftRow, 0, len(facts))
	for _, x := range facts {
		out = append(out, s.giftRow(ctx, x, briefs))
	}
	return out, next.String(), nil
}

// Shares lists what one person earned from others' gifts (upline income).
func (s *Service) Shares(ctx context.Context, userID int64, p Period, cursor string, limit int) ([]gstore.ShareRow, string, error) {
	rows, next, err := s.st.ListShares(ctx, userID, p.From.Add(-24*time.Hour), p.To.Add(48*time.Hour), gstore.ParseCursor(cursor), limit)
	if rows == nil {
		rows = []gstore.ShareRow{}
	}
	return rows, next.String(), err
}
