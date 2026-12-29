package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

const allStars = StarCompleted | StarNoHints | StarInTime

func TestPacks(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "k.db"))
	complete := func(id string, stars Stars) bool {
		t.Helper()
		e, err := s.Complete(ctx, id, 1, 1, stars, 1)
		if err != nil {
			t.Fatal(err)
		}
		return e.Pack
	}
	if complete("m", StarCompleted|StarInTime) {
		t.Error("a pack for two stars")
	}
	if !complete("m", StarCompleted|StarNoHints) {
		t.Error("no pack for the third star, won in another attempt")
	}
	if complete("m", allStars) {
		t.Error("a second pack for the same mission")
	}
	if !complete("oncall-XX1-000000", allStars) || complete("oncall-XX1-000000", allStars) {
		t.Error("a shift does not give exactly one pack")
	}
	before, err := s.Profile(ctx)
	if err != nil || before.Packs != 2 {
		t.Fatal(before.Packs, err)
	}
	draw := func(map[string]int) []string { return []string{"a", "b", "c"} }
	first, err := s.OpenPack(ctx, draw, 10)
	if err != nil || len(first) != 3 || !first[0].New || first[0].Millicores != 0 {
		t.Fatal(first, err)
	}
	second, err := s.OpenPack(ctx, func(owned map[string]int) []string {
		if owned["a"] != 1 {
			t.Errorf("draw gets %v", owned)
		}
		return []string{"d", "a", "b"}
	}, 10)
	if err != nil || !second[0].New || second[1].New || second[1].Millicores != 10 {
		t.Fatal(second, err)
	}
	if _, err := s.OpenPack(ctx, draw, 10); !errors.Is(err, ErrNoPack) {
		t.Errorf("got %v, want %v", err, ErrNoPack)
	}
	p, err := s.Profile(ctx)
	if err != nil || p.Packs != 0 || len(p.Collection) != 4 || p.Collection["a"] != 2 || p.Millicores != before.Millicores+20 {
		t.Errorf("profile %+v, %v", p, err)
	}
}

// A save of the version before the packs gets one for each mission that has
// all its stars already.
func TestPacksForOldSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	all := migrations
	migrations = all[:3]
	s, err := Open(path)
	migrations = all
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO result VALUES ('a', 7, 60, 1), ('b', 3, 60, 2), ('oncall-x', 7, 60, 3)"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = open(t, path)
	if p, err := s.Profile(context.Background()); err != nil || p.Packs != 2 {
		t.Fatal(p.Packs, err)
	}
	if e, err := s.Complete(context.Background(), "a", 1, 1, allStars, 1); err != nil || e.Pack {
		t.Error("the old mission gives a second pack", err)
	}
}

func TestBoard(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "k.db"))
	check := func(err error, want ...string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if got, err := s.Board(ctx); err != nil || !slices.Equal(got, want) {
			t.Fatalf("board %v, want %v (%v)", got, want, err)
		}
	}
	check(s.SetBoard(ctx, []string{"a", "b", "c"}), "a", "b", "c")
	check(s.SwapShift(ctx, "b", "x"), "a", "x", "c")
	check(s.SwapShift(ctx, "b", "y"), "a", "x", "c")
	check(s.SetBoard(ctx, []string{"z"}), "z")
	for _, day := range []string{"monday", "tuesday"} {
		if err := s.HideShift(ctx, day); err != nil {
			t.Fatal(err)
		}
	}
	monday, _ := s.Hidden(ctx, "monday")
	tuesday, err := s.Hidden(ctx, "tuesday")
	if monday || !tuesday || err != nil {
		t.Error(monday, tuesday, err)
	}
}
