package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// SetValue saves something of the co-op mode as JSON under a name.
func (s *Store) SetValue(ctx context.Context, name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "INSERT OR REPLACE INTO coop_value (name, value) VALUES (?, ?)", name, string(b))
	return err
}

// Value reads what SetValue saved. It tells if there was something.
func (s *Store) Value(ctx context.Context, name string, to any) (bool, error) {
	var b []byte
	err := s.db.QueryRowContext(ctx, "SELECT value FROM coop_value WHERE name = ?", name).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(b, to)
}

func (s *Store) DeleteValue(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM coop_value WHERE name = ?", name)
	return err
}

// CoopPlayer is an account that a host has accepted.
type CoopPlayer struct {
	Name string `json:"name"`
	Seen int64  `json:"seen"` // unix seconds
}

func (s *Store) CoopPlayers(ctx context.Context) ([]CoopPlayer, error) {
	out := []CoopPlayer{}
	rows, err := s.db.QueryContext(ctx, "SELECT name, seen_at FROM coop_player ORDER BY seen_at DESC, name")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var p CoopPlayer
		if err := rows.Scan(&p.Name, &p.Seen); err != nil {
			return out, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CoopHash returns the name as it was registered and the hash of the
// password, or "" for a stranger. Upper and lower case are the same.
func (s *Store) CoopHash(ctx context.Context, name string) (registered, hash string, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT name, hash FROM coop_player WHERE name = ?", name).Scan(&registered, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return registered, hash, err
}

func (s *Store) AddCoopPlayer(ctx context.Context, name, hash string) error {
	now := time.Now().Unix()
	_, err := s.db.ExecContext(ctx, "INSERT INTO coop_player (name, hash, created_at, seen_at) VALUES (?, ?, ?, ?)", name, hash, now, now)
	return err
}

func (s *Store) SeeCoopPlayer(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE coop_player SET seen_at = ? WHERE name = ?", time.Now().Unix(), name)
	return err
}

func (s *Store) RemoveCoopPlayer(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM coop_player WHERE name = ?", name)
	return err
}

// Pin is the certificate that a host showed the last time.
type Pin struct {
	Address     string
	Fingerprint string
	Host        string // username
}

// PinOf returns nil for an address without a pin.
func (s *Store) PinOf(ctx context.Context, address string) (*Pin, error) {
	return s.pin(ctx, "address = ?", address)
}

// PinWith finds a host that has moved to another address.
func (s *Store) PinWith(ctx context.Context, fingerprint string) (*Pin, error) {
	return s.pin(ctx, "fingerprint = ?", fingerprint)
}

func (s *Store) pin(ctx context.Context, where, value string) (*Pin, error) {
	var p Pin
	err := s.db.QueryRowContext(ctx, "SELECT address, fingerprint, host FROM coop_pin WHERE "+where+" ORDER BY seen_at DESC LIMIT 1", value).Scan(&p.Address, &p.Fingerprint, &p.Host)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

func (s *Store) SavePin(ctx context.Context, p Pin) error {
	_, err := s.db.ExecContext(ctx, "INSERT OR REPLACE INTO coop_pin (address, fingerprint, host, seen_at) VALUES (?, ?, ?, ?)",
		p.Address, p.Fingerprint, p.Host, time.Now().Unix())
	return err
}
