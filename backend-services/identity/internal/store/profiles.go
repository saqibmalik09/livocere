package store

import (
	"context"
	"errors"
	"time"
)

// Gender codes on the profile row. Stored as a small int so the column never
// has to be migrated when the label changes.
const (
	GenderUnset     int16 = 0
	GenderMale      int16 = 1
	GenderFemale    int16 = 2
	GenderPreferNot int16 = 3
)

// ErrCooldown means a row-level rate limit rejected the write (the username
// change window). It is a normal outcome, not a fault.
var ErrCooldown = errors.New("store: cooldown active")

// Profile is everything the profile screen renders, in one read: identity,
// display fields and wallet balances. Two round trips for one screen is the
// bug this type exists to prevent.
type Profile struct {
	UserID            int64
	Username          string
	// Country / CountryID: the display pair kept in sync on every write.
	// Country is the fast-path CHAR(2) the login/geo check reads without a
	// join; CountryID is the FK into [Country] (id, flag, name) for display.
	Country           string
	CountryID         int16
	FullName          string
	Email             string
	EmailVerified     bool
	Bio               string
	Status            string
	Location          string
	AvatarURL         string
	Birthday          string // YYYY-MM-DD, empty when unset
	Gender            int16
	Rev               int64     // bumped on every profile write; clients drop stale events
	UsernameChangedAt time.Time // zero when never changed
	Coins             int64
	Diamonds          int64
	Beans             int64
	WalletRev         int64
	CreatedAt         time.Time
	FollowerCount     int32
	FollowingCount    int32
	// ProfileViews is how many people have opened this profile (see
	// [Store.RecordVisit]); the owner's header shows it.
	ProfileViews int64
	// SentCoins / ReceivedCoins: lifetime gifting, placed on the level ladders.
	SentCoins     int64
	ReceivedCoins int64
}

// profileTail is the shared column list after the profile row itself, so the
// read path and the write path decode with one scanner.
const profileTail = `coalesce(w.coins,0), coalesce(w.diamonds,0), coalesce(w.beans,0),
	coalesce(w.rev,0), u.created_at, u.follower_count, u.following_count, u.profile_views,
	coalesce((SELECT t.sent_coins FROM user_gift_totals t WHERE t.user_id = u.id), 0),
	coalesce((SELECT t.received_coins FROM user_gift_totals t WHERE t.user_id = u.id), 0)`

type rowScanner interface{ Scan(dest ...any) error }

func scanProfile(row rowScanner) (Profile, error) {
	var p Profile
	var birthday *time.Time
	var changedAt *time.Time
	err := row.Scan(&p.UserID, &p.Username, &p.Country, &p.CountryID, &p.FullName, &p.Email, &p.EmailVerified,
		&p.Bio, &p.Status, &p.Location, &p.AvatarURL, &birthday, &p.Gender, &p.Rev,
		&changedAt, &p.Coins, &p.Diamonds, &p.Beans, &p.WalletRev, &p.CreatedAt,
		&p.FollowerCount, &p.FollowingCount, &p.ProfileViews, &p.SentCoins, &p.ReceivedCoins)
	if noRows(err) {
		return Profile{}, ErrNotFound
	}
	if err != nil {
		return Profile{}, err
	}
	if birthday != nil {
		p.Birthday = birthday.Format("2006-01-02")
	}
	if changedAt != nil {
		p.UsernameChangedAt = *changedAt
	}
	return p, nil
}

// GetProfile reads user + profile + wallet in one indexed join. The wallet is
// LEFT JOINed and coalesced so an account without a ledger entry yet reads as
// zeros instead of failing — reads never write.
func (s *Store) GetProfile(ctx context.Context, userID int64) (Profile, error) {
	return scanProfile(s.pool.QueryRow(ctx,
		`SELECT u.id, u.username, coalesce(u.country,''), coalesce(u.country_id,0),
		        coalesce(p.full_name,''), coalesce(u.email::text,''),
		        u.email_verified_at IS NOT NULL, coalesce(p.bio,''), coalesce(p.status,''),
		        coalesce(p.location,''), coalesce(p.avatar_url,''), p.birthday,
		        coalesce(p.gender,0), coalesce(p.rev,1), u.username_changed_at, `+profileTail+`
		 FROM users u
		 LEFT JOIN profiles p ON p.user_id = u.id
		 LEFT JOIN wallets  w ON w.user_id = u.id
		 WHERE u.id = $1`, userID))
}

// ProfilePatch carries only the fields the client sent; nil means "leave it".
// A partial write keeps two devices editing different fields from clobbering
// each other.
type ProfilePatch struct {
	FullName *string
	Bio      *string
	Status   *string
	Location *string
	Gender   *int16
	// Country / CountryID: set together by the caller (resolved from the
	// client's chosen id against [RefData] before this patch is built), or
	// both nil. Writing one without the other would let the fast-path column
	// and the display FK drift apart — see migration 00002's design note.
	Country   *string
	CountryID *int16
}

// Empty reports whether the patch would change nothing.
func (p ProfilePatch) Empty() bool {
	return p.FullName == nil && p.Bio == nil && p.Status == nil &&
		p.Location == nil && p.Gender == nil && p.CountryID == nil
}

// UpdateProfile applies a partial write and returns the fresh row — one round
// trip, so the caller can answer the client from the same query it wrote with
// and never has to read back.
func (s *Store) UpdateProfile(ctx context.Context, userID int64, patch ProfilePatch) (Profile, error) {
	return scanProfile(s.pool.QueryRow(ctx,
		`WITH up AS (
		     UPDATE profiles SET
		         full_name  = coalesce($2::text, full_name),
		         bio        = coalesce($3::text, bio),
		         status      = coalesce($4::text, status),
		         location   = coalesce($5::text, location),
		         gender     = coalesce($6::smallint, gender),
		         rev        = rev + 1,
		         updated_at = now()
		     WHERE user_id = $1
		     RETURNING user_id, full_name, bio, status, location, avatar_url, birthday, gender, rev
		 ),
		 uu AS (
		     -- country and country_id move together: the fast-path column the
		     -- login/geo check reads, and the FK the display join uses. Either
		     -- both change or neither does (see ProfilePatch's comment).
		     UPDATE users SET
		         country    = coalesce($7::char(2), country),
		         country_id = coalesce($8::smallint, country_id),
		         updated_at = now()
		     WHERE id = $1
		     RETURNING id, coalesce(country,'') AS country, coalesce(country_id,0) AS country_id
		 )
		 SELECT uu.id, u.username, uu.country, uu.country_id,
		        coalesce(up.full_name,''), coalesce(u.email::text,''),
		        u.email_verified_at IS NOT NULL, coalesce(up.bio,''), coalesce(up.status,''),
		        coalesce(up.location,''), coalesce(up.avatar_url,''), up.birthday,
		        up.gender, up.rev, u.username_changed_at, `+profileTail+`
		 FROM up
		 JOIN uu ON uu.id = up.user_id
		 JOIN users u ON u.id = up.user_id
		 LEFT JOIN wallets w ON w.user_id = up.user_id`,
		userID, patch.FullName, patch.Bio, patch.Status, patch.Location, patch.Gender,
		patch.Country, patch.CountryID))
}

// NextAvatarRev claims the folder number for a new picture before a byte is
// stored, so two devices uploading at once cannot write into the same key and
// leave one of them showing the other's image.
func (s *Store) NextAvatarRev(ctx context.Context, userID int64) (int32, error) {
	var rev int32
	err := s.pool.QueryRow(ctx,
		`UPDATE profiles SET avatar_rev = avatar_rev + 1 WHERE user_id = $1 RETURNING avatar_rev`,
		userID,
	).Scan(&rev)
	if noRows(err) {
		return 0, ErrNotFound
	}
	return rev, err
}

// SetAvatar points the profile at a stored picture and returns the fresh row,
// plus the key the row held before, so the caller can delete the old object
// once the new one is live. Reusing the profile scanner means the response is
// the same shape as every other profile write.
func (s *Store) SetAvatar(ctx context.Context, userID int64, key string) (Profile, string, error) {
	var previous string
	if err := s.pool.QueryRow(ctx,
		`SELECT coalesce(avatar_url,'') FROM profiles WHERE user_id = $1`, userID,
	).Scan(&previous); err != nil {
		if noRows(err) {
			return Profile{}, "", ErrNotFound
		}
		return Profile{}, "", err
	}
	p, err := scanProfile(s.pool.QueryRow(ctx,
		`WITH up AS (
		     UPDATE profiles SET avatar_url = $2, rev = rev + 1, updated_at = now()
		     WHERE user_id = $1
		     RETURNING user_id, full_name, bio, status, location, avatar_url, birthday, gender, rev
		 )
		 SELECT u.id, u.username, coalesce(u.country,''), coalesce(u.country_id,0),
		        coalesce(up.full_name,''), coalesce(u.email::text,''),
		        u.email_verified_at IS NOT NULL, coalesce(up.bio,''), coalesce(up.status,''),
		        coalesce(up.location,''), coalesce(up.avatar_url,''), up.birthday,
		        up.gender, up.rev, u.username_changed_at, `+profileTail+`
		 FROM up
		 JOIN users u ON u.id = up.user_id
		 LEFT JOIN wallets w ON w.user_id = up.user_id`,
		userID, key))
	return p, previous, err
}

// SetStatus writes only "what's on your mind". It is its own statement because
// it is typed into, i.e. called far more often than a profile save, and must
// touch one column and one index entry.
func (s *Store) SetStatus(ctx context.Context, userID int64, status string) (int64, error) {
	var rev int64
	err := s.pool.QueryRow(ctx,
		`UPDATE profiles SET status = $2, rev = rev + 1, updated_at = now()
		 WHERE user_id = $1 RETURNING rev`, userID, status,
	).Scan(&rev)
	if noRows(err) {
		return 0, ErrNotFound
	}
	return rev, err
}

// ChangeUsername renames the account, enforcing the change window in the WHERE
// clause. Two devices racing cannot both pass: the loser matches no row.
// Returns the new change timestamp, ErrCooldown when the window is still open,
// or a unique violation when another account owns the name.
func (s *Store) ChangeUsername(ctx context.Context, userID int64, username string, window time.Duration) (time.Time, error) {
	var changedAt time.Time
	err := s.pool.QueryRow(ctx,
		`UPDATE users SET username = $2, username_changed_at = now(), updated_at = now()
		 WHERE id = $1
		   AND (username_changed_at IS NULL
		        OR username_changed_at <= now() - make_interval(secs => $3))
		 RETURNING username_changed_at`,
		userID, username, window.Seconds(),
	).Scan(&changedAt)
	if noRows(err) {
		// The write matched nothing: either the account is gone or the window is
		// still open. One extra probe, only on the rejected path.
		var one int
		if probe := s.pool.QueryRow(ctx, `SELECT 1 FROM users WHERE id = $1`, userID).Scan(&one); probe != nil {
			return time.Time{}, ErrNotFound
		}
		return time.Time{}, ErrCooldown
	}
	return changedAt, err
}
