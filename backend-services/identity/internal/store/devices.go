package store

import "context"

// Device platforms.
const (
	PlatformUnknown int16 = 0
	PlatformAndroid int16 = 1
	PlatformIOS     int16 = 2
	PlatformWeb     int16 = 3
)

// UpsertDevice registers or touches a device by its hashed key and returns
// the device id. One statement, race-safe.
func (s *Store) UpsertDevice(ctx context.Context, id int64, keyHash string, platform int16, model string) (int64, error) {
	var deviceID int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO devices (id, device_key, platform, model)
		 VALUES ($1, $2, $3, nullif($4,''))
		 ON CONFLICT (device_key)
		 DO UPDATE SET last_seen = now(), platform = EXCLUDED.platform
		 RETURNING id`,
		id, keyHash, platform, model,
	).Scan(&deviceID)
	return deviceID, err
}

// CountDeviceUsers returns how many distinct accounts have used this device —
// a bounded range scan on the (device_id, user_id) primary key.
func (s *Store) CountDeviceUsers(ctx context.Context, deviceID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM user_devices WHERE device_id = $1`, deviceID,
	).Scan(&n)
	return n, err
}

// DeviceLinked reports whether this account already used this device.
func (s *Store) DeviceLinked(ctx context.Context, deviceID, userID int64) (bool, error) {
	var one int
	err := s.pool.QueryRow(ctx,
		`SELECT 1 FROM user_devices WHERE device_id = $1 AND user_id = $2`,
		deviceID, userID,
	).Scan(&one)
	if noRows(err) {
		return false, nil
	}
	return err == nil, err
}

// LinkUserDevice records account↔device usage (idempotent).
func (s *Store) LinkUserDevice(ctx context.Context, deviceID, userID int64) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_devices (device_id, user_id) VALUES ($1, $2)
		 ON CONFLICT (device_id, user_id) DO UPDATE SET last_seen = now()`,
		deviceID, userID,
	)
	return err
}
