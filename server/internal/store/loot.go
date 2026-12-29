package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrNoPack means that the player has no closed pack.
var ErrNoPack = errors.New("no pack to open")

// Card is one of the cards of a pack.
type Card struct {
	ID         string `json:"id"`
	New        bool   `json:"new"`
	Millicores int    `json:"millicores"` // the pay for a copy
}

func collection(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (map[string]int, error) {
	out := map[string]int{}
	rows, err := db.QueryContext(ctx, "SELECT id, copies FROM collectible")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return out, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// OpenPack opens the oldest pack. draw gets what the player owns and returns
// the cards; a card that is not new pays copyPay millicores. All or nothing
// is saved, so a pack cannot get lost.
func (s *Store) OpenPack(ctx context.Context, draw func(owned map[string]int) []string, copyPay int) ([]Card, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var mission string
	err = tx.QueryRowContext(ctx, "SELECT mission_id FROM pack WHERE opened_at = 0 ORDER BY won_at, mission_id LIMIT 1").Scan(&mission)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoPack
	}
	if err != nil {
		return nil, err
	}
	owned, err := collection(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var cards []Card
	pay := 0
	for _, id := range draw(owned) {
		c := Card{ID: id, New: owned[id] == 0}
		if !c.New {
			c.Millicores = copyPay
		}
		pay += c.Millicores
		owned[id]++
		cards = append(cards, c)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO collectible (id, copies, found_at) VALUES (?, 1, ?)
			ON CONFLICT (id) DO UPDATE SET copies = copies + 1`, id, now.UnixNano()); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE pack SET opened_at = ? WHERE mission_id = ?", now.Unix(), mission); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE player SET millicores = millicores + ? WHERE id = 1", pay); err != nil {
		return nil, err
	}
	return cards, tx.Commit()
}

// Board lists the codes of the shifts on offer.
func (s *Store) Board(ctx context.Context) ([]string, error) {
	return s.ids(ctx, "SELECT code FROM shift_board ORDER BY slot")
}

// SetBoard replaces the shifts on offer.
func (s *Store) SetBoard(ctx context.Context, codes []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM shift_board"); err != nil {
		return err
	}
	for i, c := range codes {
		if _, err := tx.ExecContext(ctx, "INSERT INTO shift_board (slot, code) VALUES (?, ?)", i, c); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SwapShift puts another shift in the place of one on offer, if it is there.
func (s *Store) SwapShift(ctx context.Context, old, code string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE shift_board SET code = ? WHERE code = ?", code, old)
	return err
}

// HideShift takes the challenge of the day off the page. Only the last one
// matters: tomorrow there is another.
func (s *Store) HideShift(ctx context.Context, code string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM shift_hidden"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO shift_hidden (code) VALUES (?)", code); err != nil {
		return err
	}
	return tx.Commit()
}

// Hidden tells if the player has removed a challenge of the day.
func (s *Store) Hidden(ctx context.Context, code string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM shift_hidden WHERE code = ?", code).Scan(&n)
	return n > 0, err
}
