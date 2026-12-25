package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// Live tests call the free, no-key endpoints of the real API. They make no
// documents and never send a key. Run them with:
//
//	RECEIPTEDIT_LIVE=1 go test -run Live -v ./...
//
// RECEIPTEDIT_BASE_URL changes the host (default https://receiptedit.com).

func liveRun(t *testing.T, args ...string) result {
	t.Helper()
	if os.Getenv("RECEIPTEDIT_LIVE") != "1" {
		t.Skip("set RECEIPTEDIT_LIVE=1 to call the real API")
	}
	env := map[string]string{"RECEIPTEDIT_BASE_URL": os.Getenv("RECEIPTEDIT_BASE_URL")}
	r := runCLI(t, nil, env, args...)
	// Space out live calls so the per-minute limit is not hit.
	time.Sleep(time.Second)
	return r
}

func TestLiveTaxZip(t *testing.T) {
	r := liveRun(t, "tax", "98101")
	if r.code != 0 || !strings.Contains(r.stdout, "ZIP 98101, Washington (WA)") || !strings.Contains(r.stdout, "Sales tax rate: ") {
		t.Fatalf("%+v", r)
	}
	t.Log("\n" + r.stdout)
	r = liveRun(t, "tax", "98101", "--json")
	var z struct {
		StateCode string  `json:"state_code"`
		RatePct   float64 `json:"rate_pct"`
	}
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &z) != nil || z.StateCode != "WA" || z.RatePct < 6.5 {
		t.Fatalf("%+v", r)
	}
}

func TestLiveTaxState(t *testing.T) {
	r := liveRun(t, "tax", "WA")
	if r.code != 0 || !strings.Contains(r.stdout, "Washington (WA)") || !strings.Contains(r.stdout, "State sales tax: 6.5%") {
		t.Fatalf("%+v", r)
	}
	t.Log("\n" + r.stdout)
}

func TestLiveLayouts(t *testing.T) {
	r := liveRun(t, "layouts")
	if r.code != 0 || !strings.Contains(r.stdout, "thermal") || !strings.Contains(r.stdout, "classic") {
		t.Fatalf("%+v", r)
	}
	t.Log("\n" + r.stdout)
}
