// Package store keeps the player's progress in SQLite.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"net/url"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure Go driver
)

// Stars is a bitmask, so that stars won in different attempts add up.
type Stars int

const (
	StarCompleted Stars = 1 << iota
	StarNoHints
	StarInTime
)

func (s Stars) Count() int { return bits.OnesCount(uint(s)) }

// migrations run in order. Never edit one that was released: append.
var migrations = []string{`
CREATE TABLE player (
	id         INTEGER PRIMARY KEY CHECK (id = 1),
	xp         INTEGER NOT NULL DEFAULT 0,
	millicores INTEGER NOT NULL DEFAULT 0
);
INSERT INTO player (id) VALUES (1);
CREATE TABLE result (
	mission_id   TEXT PRIMARY KEY,
	stars        INTEGER NOT NULL,
	best_seconds INTEGER NOT NULL,
	completed_at INTEGER NOT NULL
);
CREATE TABLE active_mission (
	id         INTEGER PRIMARY KEY CHECK (id = 1),
	mission_id TEXT NOT NULL,
	started_at INTEGER NOT NULL,
	hints      INTEGER NOT NULL
);
`, `
CREATE TABLE upgrade (
	id        TEXT PRIMARY KEY,
	bought_at INTEGER NOT NULL
);
ALTER TABLE active_mission ADD COLUMN wave INTEGER NOT NULL DEFAULT 1;
ALTER TABLE active_mission ADD COLUMN budget_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE active_mission ADD COLUMN baseline BLOB NOT NULL DEFAULT '';
`, `
ALTER TABLE active_mission ADD COLUMN sim INTEGER NOT NULL DEFAULT 0;
ALTER TABLE active_mission ADD COLUMN powers BLOB NOT NULL DEFAULT '';
CREATE TABLE attempt (
	mission_id TEXT PRIMARY KEY,
	hints      INTEGER NOT NULL,
	spent_ms   INTEGER NOT NULL,
	failures   INTEGER NOT NULL
);
CREATE TABLE achievement (
	id        TEXT PRIMARY KEY,
	earned_at INTEGER NOT NULL
);
`, `
CREATE TABLE pack (
	mission_id TEXT PRIMARY KEY,
	won_at     INTEGER NOT NULL,
	opened_at  INTEGER NOT NULL DEFAULT 0
);
INSERT INTO pack (mission_id, won_at) SELECT mission_id, completed_at FROM result WHERE stars = 7;
CREATE TABLE collectible (
	id       TEXT PRIMARY KEY,
	copies   INTEGER NOT NULL,
	found_at INTEGER NOT NULL
);
CREATE TABLE shift_board (
	slot INTEGER PRIMARY KEY,
	code TEXT NOT NULL
);
CREATE TABLE shift_hidden (
	code TEXT PRIMARY KEY
);
`, `
ALTER TABLE active_mission ADD COLUMN coop BLOB NOT NULL DEFAULT '';
CREATE TABLE coop_value (
	name  TEXT PRIMARY KEY,
	value BLOB NOT NULL
);
CREATE TABLE coop_player (
	name       TEXT PRIMARY KEY COLLATE NOCASE,
	hash       TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	seen_at    INTEGER NOT NULL
);
CREATE TABLE coop_pin (
	address     TEXT PRIMARY KEY,
	fingerprint TEXT NOT NULL,
	host        TEXT NOT NULL,
	seen_at     INTEGER NOT NULL
);
`}

type Store struct{ db *sql.DB }

// Open creates or upgrades the database at path.
func Open(path string) (*Store, error) {
	// A rollback journal, not WAL: WAL needs shared memory, which network
	// volumes do not always provide.
	q := url.Values{"_pragma": {"journal_mode(DELETE)", "synchronous(FULL)", "busy_timeout(5000)", "temp_store(MEMORY)"}}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v > len(migrations) {
		return fmt.Errorf("the database is at version %d, newer than this server", v)
	}
	for ; v < len(migrations); v++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[v] + fmt.Sprintf("PRAGMA user_version = %d;", v+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

type Result struct {
	Stars       Stars `json:"-"`
	BestSeconds int   `json:"bestSeconds"`
}

func (r Result) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{
		"stars":       r.Stars.Count(),
		"noHints":     r.Stars&StarNoHints != 0,
		"inTime":      r.Stars&StarInTime != 0,
		"bestSeconds": r.BestSeconds,
	})
}

type Profile struct {
	XP         int               `json:"xp"`
	Rank       int               `json:"rank"`
	NextRankXP int               `json:"nextRankXp"` // 0 at the last rank
	Millicores int               `json:"millicores"`
	Results    map[string]Result `json:"results"`
	Upgrades   []string          `json:"upgrades"`

	Achievements []string `json:"achievements"` // in the order they were earned
	Shifts       int      `json:"shifts"`       // solved in the On-Call Mode

	Coop map[string]Result `json:"coop"` // incidents solved with a friend, apart from the campaign

	Packs      int            `json:"packs"`      // won and still closed
	Collection map[string]int `json:"collection"` // copies of each collectible
}

// shifts selects the results of the On-Call Mode. There may be many, so the
// profile only counts them.
const shifts = "mission_id LIKE 'oncall-%'"

// CoopPrefix marks the results of the co-op mode, which open nothing in the
// campaign and count for none of its achievements.
const CoopPrefix = "coop-"

// Owns tells if the player has bought an upgrade.
func (p Profile) Owns(id string) bool { return slices.Contains(p.Upgrades, id) }

// rankXP is the XP that each rank needs, from Intern to Cluster Whisperer.
// The names live in the translation files of the frontend.
var rankXP = []int{0, 150, 500, 1200, 2400, 4200}

func rank(xp int) (level, next int) {
	for level+1 < len(rankXP) && xp >= rankXP[level+1] {
		level++
	}
	if level+1 < len(rankXP) {
		next = rankXP[level+1]
	}
	return level, next
}

func (s *Store) Profile(ctx context.Context) (Profile, error) {
	p := Profile{Results: map[string]Result{}, Coop: map[string]Result{}, Upgrades: []string{}, Achievements: []string{}, Collection: map[string]int{}}
	if err := s.db.QueryRowContext(ctx, "SELECT xp, millicores FROM player WHERE id = 1").Scan(&p.XP, &p.Millicores); err != nil {
		return p, err
	}
	p.Rank, p.NextRankXP = rank(p.XP)
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM result WHERE "+shifts).Scan(&p.Shifts); err != nil {
		return p, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT mission_id, stars, best_seconds FROM result WHERE NOT "+shifts)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var r Result
		if err := rows.Scan(&id, &r.Stars, &r.BestSeconds); err != nil {
			return p, err
		}
		if strings.HasPrefix(id, CoopPrefix) {
			p.Coop[id] = r
		} else {
			p.Results[id] = r
		}
	}
	if err := rows.Err(); err != nil {
		return p, err
	}
	rows.Close() // the database has a single connection
	if p.Upgrades, err = s.ids(ctx, "SELECT id FROM upgrade ORDER BY bought_at, id"); err != nil {
		return p, err
	}
	if p.Achievements, err = s.ids(ctx, "SELECT id FROM achievement ORDER BY earned_at, id"); err != nil {
		return p, err
	}
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM pack WHERE opened_at = 0").Scan(&p.Packs); err != nil {
		return p, err
	}
	p.Collection, err = collection(ctx, s.db)
	return p, err
}

// Result returns nil for a mission that was never completed.
func (s *Store) Result(ctx context.Context, missionID string) (*Result, error) {
	var r Result
	err := s.db.QueryRowContext(ctx, "SELECT stars, best_seconds FROM result WHERE mission_id = ?", missionID).Scan(&r.Stars, &r.BestSeconds)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

func (s *Store) ids(ctx context.Context, query string) ([]string, error) {
	out := []string{}
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return out, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Award records achievements. One that the player has already keeps its date.
func (s *Store) Award(ctx context.Context, ids []string) error {
	now := time.Now().UnixNano()
	for i, id := range ids {
		if _, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO achievement (id, earned_at) VALUES (?, ?)", id, now+int64(i)); err != nil {
			return err
		}
	}
	return nil
}

// Attempt is what an unfinished mission leaves behind: the hints already seen,
// the time already spent, and how many times a boss won.
type Attempt struct {
	Hints    int
	Spent    time.Duration
	Failures int
}

func (s *Store) SaveAttempt(ctx context.Context, missionID string, a Attempt) error {
	_, err := s.db.ExecContext(ctx, "INSERT OR REPLACE INTO attempt (mission_id, hints, spent_ms, failures) VALUES (?, ?, ?, ?)",
		missionID, a.Hints, a.Spent.Milliseconds(), a.Failures)
	return err
}

// LoadAttempt returns the zero value for a mission without attempts.
func (s *Store) LoadAttempt(ctx context.Context, missionID string) (Attempt, error) {
	var a Attempt
	var ms int64
	err := s.db.QueryRowContext(ctx, "SELECT hints, spent_ms, failures FROM attempt WHERE mission_id = ?", missionID).Scan(&a.Hints, &ms, &a.Failures)
	if errors.Is(err, sql.ErrNoRows) {
		return a, nil
	}
	a.Spent = time.Duration(ms) * time.Millisecond
	return a, err
}

var (
	ErrOwned = errors.New("already bought")
	ErrPoor  = errors.New("not enough millicores")
)

// Buy pays for an upgrade.
func (s *Store) Buy(ctx context.Context, id string, price int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM upgrade WHERE id = ?", id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrOwned
	}
	res, err := tx.ExecContext(ctx, "UPDATE player SET millicores = millicores - ? WHERE id = 1 AND millicores >= ?", price, price)
	if err != nil {
		return err
	}
	if paid, err := res.RowsAffected(); err != nil || paid == 0 {
		return errors.Join(ErrPoor, err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO upgrade (id, bought_at) VALUES (?, ?)", id, time.Now().UnixNano()); err != nil {
		return err
	}
	return tx.Commit()
}

// BaseReward is the pay of a mission, in millicores, for each world number.
const BaseReward = 100

// Reward is what a mission pays in total for a number of stars: the base times
// the world, plus 20% for each star.
func Reward(world, stars int) int {
	if stars == 0 {
		return 0
	}
	return BaseReward * world * (5 + stars) / 5
}

// XP is the experience that a mission gives in total for a number of stars.
func XP(difficulty, stars int) int {
	if stars == 0 {
		return 0
	}
	return 50*difficulty + 10*stars
}

type Earned struct {
	Stars      int  `json:"stars"` // of this attempt
	NoHints    bool `json:"noHints"`
	InTime     bool `json:"inTime"`
	Seconds    int  `json:"seconds"`
	Millicores int  `json:"millicores"`
	XP         int  `json:"xp"`
	Pack       bool `json:"pack"` // the third star came with a pack
}

// Complete records a finished mission and closes the active one. Replays pay
// only the difference made by new stars, so a mission cannot be farmed. The
// first time that a mission has all its stars, it also gives a pack.
func (s *Store) Complete(ctx context.Context, missionID string, world, difficulty int, stars Stars, seconds int) (Earned, error) {
	e := Earned{Stars: stars.Count(), NoHints: stars&StarNoHints != 0, InTime: stars&StarInTime != 0, Seconds: seconds}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return e, err
	}
	defer tx.Rollback()
	var old Stars
	err = tx.QueryRowContext(ctx, "SELECT stars FROM result WHERE mission_id = ?", missionID).Scan(&old)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return e, err
	}
	all := old | stars
	e.Millicores = Reward(world, all.Count()) - Reward(world, old.Count())
	e.XP = XP(difficulty, all.Count()) - XP(difficulty, old.Count())
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO result (mission_id, stars, best_seconds, completed_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (mission_id) DO UPDATE SET
			stars = excluded.stars,
			best_seconds = min(best_seconds, excluded.best_seconds)`,
		missionID, int(all), seconds, time.Now().Unix()); err != nil {
		return e, err
	}
	if all.Count() == 3 {
		res, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO pack (mission_id, won_at) VALUES (?, ?)", missionID, time.Now().Unix())
		if err != nil {
			return e, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return e, err
		}
		e.Pack = n > 0
	}
	if _, err := tx.ExecContext(ctx, "UPDATE player SET xp = xp + ?, millicores = millicores + ? WHERE id = 1", e.XP, e.Millicores); err != nil {
		return e, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM active_mission"); err != nil {
		return e, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM attempt WHERE mission_id = ?", missionID); err != nil {
		return e, err
	}
	return e, tx.Commit()
}

// Active is the mission in progress. It lets a restarted server carry on.
type Active struct {
	MissionID string
	StartedAt time.Time
	Hints     int
	Wave      int           // how many waves have arrived, from 1
	Budget    time.Duration // error budget left, for bosses
	Baseline  []byte        // objects as the game created them, for the Diff Lens
	Sim       bool          // the cluster lacks a feature, simulated checks
	Powers    Powers
	Coop      Coop
}

// Coop is what a co-op game has more than a solo one.
type Coop struct {
	Game  string         `json:"game,omitempty"`  // different for each game, so that a reward is paid once
	Hints map[string]int `json:"hints,omitempty"` // seen, for each task
}

// Powers records what a boss fight has used of the upgrades that work once.
// Times are unix milliseconds, 0 when unused.
type Powers struct {
	ShieldUntil    int64 `json:"shieldUntil,omitempty"`
	OverdriveUntil int64 `json:"overdriveUntil,omitempty"`
	Respawned      bool  `json:"respawned,omitempty"`
}

func (s *Store) SaveActive(ctx context.Context, a Active) error {
	powers, err := json.Marshal(a.Powers)
	if err != nil {
		return err
	}
	coop, err := json.Marshal(a.Coop)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "INSERT OR REPLACE INTO active_mission (id, mission_id, started_at, hints, wave, budget_ms, baseline, sim, powers, coop) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		a.MissionID, a.StartedAt.Unix(), a.Hints, a.Wave, a.Budget.Milliseconds(), string(a.Baseline), a.Sim, string(powers), string(coop))
	return err
}

func (s *Store) ClearActive(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM active_mission")
	return err
}

// LoadActive returns nil when no mission is in progress.
func (s *Store) LoadActive(ctx context.Context) (*Active, error) {
	var a Active
	var started, budget int64
	var powers, coop []byte
	err := s.db.QueryRowContext(ctx, "SELECT mission_id, started_at, hints, wave, budget_ms, baseline, sim, powers, coop FROM active_mission").
		Scan(&a.MissionID, &started, &a.Hints, &a.Wave, &budget, &a.Baseline, &a.Sim, &powers, &coop)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err == nil && len(powers) > 0 {
		err = json.Unmarshal(powers, &a.Powers)
	}
	if err == nil && len(coop) > 0 {
		err = json.Unmarshal(coop, &a.Coop)
	}
	a.StartedAt = time.Unix(started, 0)
	a.Budget = time.Duration(budget) * time.Millisecond
	return &a, err
}
