package devseed

import (
	"encoding/json"
	"math/rand"
	"testing"
	"time"
)

func TestCheckDev(t *testing.T) {
	env := func(v string) func(string) string {
		return func(string) string { return v }
	}
	if err := CheckDev(env("dev")); err != nil {
		t.Fatalf("dev should pass: %v", err)
	}
	for _, v := range []string{"", "prod", "production", "Dev"} {
		if err := CheckDev(env(v)); err != ErrNotDev {
			t.Errorf("env %q: want ErrNotDev, got %v", v, err)
		}
	}
}

func TestCitiesConsistent(t *testing.T) {
	if err := Validate(Cities); err != nil {
		t.Fatal(err)
	}
	countries := map[string]bool{}
	for _, c := range Cities {
		countries[c.Country] = true
	}
	if len(countries) < 30 || len(Cities) < 50 {
		t.Errorf("want >=30 countries and >=50 cities, got %d/%d", len(countries), len(Cities))
	}
}

func TestValidateRejectsBadRows(t *testing.T) {
	bad := [][]City{
		{{"fr", "Paris", 48, 2, 1}},
		{{"FR", "Paris", 91, 2, 1}},
		{{"FR", "Paris", 48, 181, 1}},
		{{"FR", "Paris", 48, 2, 0}},
		{{"FR", "Paris", 48, 2, 1}, {"FR", "Paris", 48, 2, 1}},
	}
	for i, b := range bad {
		if Validate(b) == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func TestGenerate(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	events, err := Generate(rand.New(rand.NewSource(1)), 5000, 30, now, Cities)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 5000 {
		t.Fatalf("got %d events", len(events))
	}
	byCity := map[string]int{}
	byCountry := map[string]bool{}
	for _, e := range events {
		if e.Time.After(now) || e.Time.Before(now.Add(-30*24*time.Hour)) {
			t.Fatalf("time %v outside 30d window", e.Time)
		}
		var m struct {
			Country string  `json:"_geo_country"`
			City    string  `json:"_geo_city"`
			Lat     float64 `json:"_geo_lat"`
			Lon     float64 `json:"_geo_lon"`
		}
		if err := json.Unmarshal(e.Metadata, &m); err != nil {
			t.Fatal(err)
		}
		var ref *City
		for i := range Cities {
			if Cities[i].Name == m.City {
				ref = &Cities[i]
			}
		}
		if ref == nil || ref.Country != m.Country {
			t.Fatalf("inconsistent country/city: %+v", m)
		}
		if d := m.Lat - ref.Lat; d > 0.06 || d < -0.06 {
			t.Fatalf("lat too far from %s", m.City)
		}
		if d := m.Lon - ref.Lon; d > 0.06 || d < -0.06 {
			t.Fatalf("lon too far from %s", m.City)
		}
		byCity[m.City]++
		byCountry[m.Country] = true
	}
	if byCity["Paris"] <= byCity["Auckland"]*5 {
		t.Errorf("weighting not uneven: Paris=%d Auckland=%d", byCity["Paris"], byCity["Auckland"])
	}
	if len(byCountry) < 30 {
		t.Errorf("only %d countries hit", len(byCountry))
	}
}

func TestGenerateRejectsBadArgs(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	if _, err := Generate(rng, 0, 30, time.Now(), Cities); err == nil {
		t.Error("n=0 should fail")
	}
	if _, err := Generate(rng, 10, 0, time.Now(), Cities); err == nil {
		t.Error("days=0 should fail")
	}
}
