package store

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestRewardFollowsStars(t *testing.T) {
	for _, c := range []struct{ world, stars, want int }{{1, 0, 0}, {1, 1, 120}, {1, 3, 160}, {6, 3, 960}} {
		if got := Reward(c.world, c.stars); got != c.want {
			t.Errorf("Reward(%d, %d) = %d, want %d", c.world, c.stars, got, c.want)
		}
	}
	// The cheapest upgrade costs 150m and must be affordable after 2 missions.
	if 2*Reward(1, 1) < 150 {
		t.Error("the first purchase takes more than 2 missions")
	}
}

func TestReplayPaysOnlyNewStars(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	s := open(t, path)
	for i, c := range []struct {
		stars     Stars
		seconds   int
		pay, best int
	}{
		{StarCompleted, 500, 120, 500},
		{StarCompleted, 300, 0, 300},
		{StarCompleted | StarInTime, 400, 20, 300},
		{StarCompleted | StarNoHints, 900, 20, 300},
		{StarCompleted | StarNoHints | StarInTime, 100, 0, 100},
	} {
		e, err := s.Complete(ctx, "m", 1, 1, c.stars, c.seconds)
		if err != nil {
			t.Fatal(err)
		}
		if e.Millicores != c.pay {
			t.Errorf("attempt %d pays %d, want %d", i, e.Millicores, c.pay)
		}
		p, err := s.Profile(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if p.Results["m"].BestSeconds != c.best {
			t.Errorf("attempt %d: best is %d, want %d", i, p.Results["m"].BestSeconds, c.best)
		}
	}

	// Progress survives a restart.
	s.Close()
	p, err := open(t, path).Profile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.Millicores != 160 || p.XP != XP(1, 3) || p.Results["m"].Stars.Count() != 3 {
		t.Errorf("after a restart the profile is %+v", p)
	}
}

func TestActiveMission(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "k.db"))
	if a, err := s.LoadActive(ctx); a != nil || err != nil {
		t.Fatal(a, err)
	}
	want := Active{MissionID: "m", StartedAt: time.Unix(1000, 0), Hints: 2, Wave: 3, Budget: 90 * time.Second, Baseline: []byte(`{"a":1}`)}
	if err := s.SaveActive(ctx, want); err != nil {
		t.Fatal(err)
	}
	if a, err := s.LoadActive(ctx); err != nil || !reflect.DeepEqual(*a, want) {
		t.Fatal(a, err)
	}
	if _, err := s.Complete(ctx, "m", 1, 1, StarCompleted, 1); err != nil {
		t.Fatal(err)
	}
	if a, err := s.LoadActive(ctx); a != nil || err != nil {
		t.Fatal("completing must close the active mission", a, err)
	}
}

func TestBuy(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "k.db"))
	if _, err := s.Complete(ctx, "m", 1, 1, StarCompleted|StarNoHints|StarInTime, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.Buy(ctx, "dear", 161); !errors.Is(err, ErrPoor) {
		t.Errorf("got %v, want %v", err, ErrPoor)
	}
	if err := s.Buy(ctx, "cheap", 150); err != nil {
		t.Fatal(err)
	}
	if err := s.Buy(ctx, "cheap", 5); !errors.Is(err, ErrOwned) {
		t.Errorf("got %v, want %v", err, ErrOwned)
	}
	p, err := s.Profile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.Millicores != 10 || !p.Owns("cheap") || p.Owns("dear") {
		t.Errorf("profile is %+v", p)
	}
}

// A save made by the first release opens in this one.
func TestUpgradeFromFirstRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	all := migrations
	migrations = all[:1]
	s, err := Open(path)
	migrations = all
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("UPDATE player SET millicores = 160; INSERT INTO active_mission VALUES (1, 'm', 1000, 1)"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = open(t, path)
	p, err := s.Profile(context.Background())
	if err != nil || p.Millicores != 160 {
		t.Fatal(p, err)
	}
	if a, err := s.LoadActive(context.Background()); err != nil || a.Wave != 1 || a.Hints != 1 {
		t.Fatal(a, err)
	}
}

// A save of 0.7.0 keeps everything when the co-op mode arrives.
func TestUpgradeFromBeforeCoop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	all := migrations
	migrations = all[:4]
	s, err := Open(path)
	migrations = all
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"UPDATE player SET millicores = 1234, xp = 987",
		"INSERT INTO active_mission (id, mission_id, started_at, hints) VALUES (1, 'w1-m1', 1000, 2)",
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	s = open(t, path)
	p, err := s.Profile(t.Context())
	if err != nil || p.Millicores != 1234 || p.XP != 987 || len(p.Coop) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if a, err := s.LoadActive(t.Context()); err != nil || a.MissionID != "w1-m1" || a.Hints != 2 {
		t.Fatalf("%+v %v", a, err)
	}
}
