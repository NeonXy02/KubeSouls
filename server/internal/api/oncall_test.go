package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"kubesouls/internal/cluster"
	"kubesouls/internal/engine"
	"kubesouls/internal/mission"
	"kubesouls/internal/oncall"
	"kubesouls/internal/store"
)

type onCallPage struct {
	Daily  *missionView  `json:"daily"`
	Offers []missionView `json:"offers"`
}

func TestRemoveShift(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	library, err := oncall.Load("../../../charts/kubesouls/oncall", mission.Vars{WorkloadImage: "r/w:1", WorkloadRepo: "r/w", WorkloadTag: "1"})
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(nil, db, nil, library, time.Hour, func() {})
	srv := &Server{Token: "right", Engine: e, Store: db, World: func() cluster.World { return cluster.World{} }, Hub: NewHub()}
	alone(t, srv)
	h := srv.Handler()
	cookie := &http.Cookie{Name: cookieName, Value: srv.session()}
	ask := func(method, path string, want int) (p onCallPage) {
		t.Helper()
		w := do(h, method, "/api/oncall"+path, "http://game.test", "", cookie)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		if want == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	solve := func(code string) {
		t.Helper()
		if _, err := db.Complete(t.Context(), oncall.Prefix+code, 2, 2, store.StarCompleted, 60); err != nil {
			t.Fatal(err)
		}
	}

	p := ask("POST", "/offers?difficulty=2", 200)
	if len(p.Offers) != 1 || p.Daily == nil {
		t.Fatalf("page %+v", p)
	}
	code := p.Offers[0].Shift.Code
	if again := ask("GET", "", 200); again.Offers[0].Shift.Code != code {
		t.Error("the page forgets its shifts")
	}
	ask("POST", "/"+code+"/remove", 409) // not completed yet
	solve(code)
	p = ask("POST", "/"+code+"/remove", 200)
	if len(p.Offers) != 1 || p.Offers[0].Shift.Code == code || p.Offers[0].Difficulty != 2 || p.Offers[0].Shift.Result != nil {
		t.Errorf("no new shift in the place of the old one: %+v", p.Offers)
	}
	if p = ask("POST", "/"+code+"/open", 200); p.Offers[0].Shift.Result == nil {
		t.Error("the result of a removed shift is lost")
	}
	if profile, err := db.Profile(t.Context()); err != nil || profile.Shifts != 1 {
		t.Error("the count of the shifts changed", profile.Shifts, err)
	}

	daily := p.Daily.Shift.Code
	solve(daily)
	if p = ask("POST", "/"+daily+"/remove", 200); p.Daily != nil || len(p.Offers) != 1 {
		t.Errorf("the challenge of the day is still there: %+v", p)
	}
	ask("POST", "/nonsense/open", 404)
}
