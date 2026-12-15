package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// User is one LinkFlow account (always a Google account).
type User struct {
	ID          int64
	GoogleSub   string
	Email       string
	DisplayName string
	AvatarURL   string
}

const userCols = `id, COALESCE(google_sub, ''), email, display_name, avatar_url`

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	u := &User{}
	if err := row.Scan(&u.ID, &u.GoogleSub, &u.Email, &u.DisplayName, &u.AvatarURL); err != nil {
		return nil, notFound(err)
	}
	return u, nil
}

// UserByID loads a user.
func (s *Store) UserByID(ctx context.Context, id int64) (*User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
}

// UpsertGoogleUser finds the user by Google subject, then by email (linking the subject), or
// creates one. Name and picture are refreshed on every sign-in.
func (s *Store) UpsertGoogleUser(ctx context.Context, sub, email, name, avatar string) (*User, error) {
	now := s.Now()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	u, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE google_sub = ?`, sub))
	if errors.Is(err, ErrNotFound) {
		u, err = scanUser(tx.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE email = ?`, email))
	}
	switch {
	case errors.Is(err, ErrNotFound):
		if name == "" {
			name = email
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO users (google_sub, email, display_name, avatar_url, created_at, last_login_at)
			VALUES (?, ?, ?, ?, ?, ?)`, sub, email, name, avatar, now, now)
		if err != nil {
			return nil, err
		}
		id, _ := res.LastInsertId()
		u = &User{ID: id}
	case err != nil:
		return nil, err
	default:
		if name == "" {
			name = u.DisplayName
		}
		if avatar == "" {
			avatar = u.AvatarURL
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET google_sub = ?, email = ?, display_name = ?, avatar_url = ?, last_login_at = ? WHERE id = ?`,
			sub, email, name, avatar, now, u.ID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.UserByID(ctx, u.ID)
}

// Device is one desktop sign-in.
type Device struct {
	ID         int64   `json:"id"`
	Label      string  `json:"label"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt string  `json:"last_used_at"`
	ExpiresAt  *string `json:"expires_at"`
}

// CreateDevice stores a new device token (its hash only) and returns the device ID.
func (s *Store) CreateDevice(ctx context.Context, userID int64, label, rawToken string) (int64, error) {
	now := s.Now()
	if len(label) > 100 {
		label = label[:100]
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO devices (user_id, label, token_hash, created_at, last_used_at) VALUES (?, ?, ?, ?, ?)`,
		userID, label, HashToken(rawToken), now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeviceByToken finds the device and user for a raw token that has not expired. It refreshes
// last_used_at at most once an hour.
func (s *Store) DeviceByToken(ctx context.Context, rawToken string) (deviceID, userID int64, err error) {
	now := s.Now()
	var lastUsed string
	err = s.DB.QueryRowContext(ctx, `SELECT id, user_id, last_used_at FROM devices
		WHERE token_hash = ? AND (expires_at IS NULL OR expires_at > ?)`, HashToken(rawToken), now).Scan(&deviceID, &userID, &lastUsed)
	if err != nil {
		return 0, 0, notFound(err)
	}
	if t, perr := time.Parse(TimeFormat, lastUsed); perr != nil || s.now().Sub(t) > time.Hour {
		_, _ = s.DB.ExecContext(ctx, `UPDATE devices SET last_used_at = ? WHERE id = ?`, now, deviceID)
	}
	return deviceID, userID, nil
}

// Devices lists a user's devices, most recently used first.
func (s *Store) Devices(ctx context.Context, userID int64) ([]Device, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, label, created_at, last_used_at, expires_at FROM devices
		WHERE user_id = ? ORDER BY last_used_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var d Device
		var exp sql.NullString
		if err := rows.Scan(&d.ID, &d.Label, &d.CreatedAt, &d.LastUsedAt, &exp); err != nil {
			return nil, err
		}
		if exp.Valid {
			d.ExpiresAt = &exp.String
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DeleteDevice removes one of the user's devices; ErrNotFound if it is not theirs.
func (s *Store) DeleteDevice(ctx context.Context, userID, deviceID int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM devices WHERE id = ? AND user_id = ?`, deviceID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateWebSession stores a browser sign-in and returns its CSRF token.
func (s *Store) CreateWebSession(ctx context.Context, userID int64, rawToken string, ttl time.Duration) (string, error) {
	csrf := RandomHex(24)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO web_sessions (token_hash, user_id, csrf, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
		HashToken(rawToken), userID, csrf, s.Now(), s.now().Add(ttl).UTC().Format(TimeFormat))
	return csrf, err
}

// WebSession finds the user and CSRF token of a browser sign-in that has not expired.
func (s *Store) WebSession(ctx context.Context, rawToken string) (userID int64, csrf string, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT user_id, csrf FROM web_sessions WHERE token_hash = ? AND expires_at > ?`,
		HashToken(rawToken), s.Now()).Scan(&userID, &csrf)
	return userID, csrf, notFound(err)
}

// DeleteWebSession ends a browser sign-in.
func (s *Store) DeleteWebSession(ctx context.Context, rawToken string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM web_sessions WHERE token_hash = ?`, HashToken(rawToken))
	return err
}

// PurgeExpired removes expired browser sign-ins and devices.
func (s *Store) PurgeExpired(ctx context.Context) error {
	now := s.Now()
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM web_sessions WHERE expires_at <= ?`, now); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM devices WHERE expires_at IS NOT NULL AND expires_at <= ?`, now)
	return err
}
