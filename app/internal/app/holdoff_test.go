// ENGMODEL-OWNER-UNIT: FU-HD-APP
package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labeth/open-dso-core/simdemo"
	"github.com/labeth/open-dso-core/simdemo/demotest"
)

// The trigger's holdoff goes to this scope's 30 s, not to the 10 s of the scopes
// before it, by the panel, the page and a recalled setup, and the page is told so.
// TRLC-LINKS: REQ-DSO-011
func TestHoldoffOfThirtySecondsIsKept(t *testing.T) {
	profile, demo := demoFiles(t)
	d, err := simdemo.ParseDemo(demo)
	if err != nil {
		t.Fatal(err)
	}
	var h http.Handler
	_, env := demotest.Start(t, profile, d, simdemo.Options{Version: "test", Serve: func(x http.Handler) { h = x }})
	post := func(path, body string) {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"ok":false`) {
			t.Fatalf("%s %s: %d %s", path, body, w.Code, w.Body)
		}
	}
	is := func(how string, want float64) {
		t.Helper()
		if got := env.Model.State().Trigger.Active().HoldoffS; got != want {
			t.Errorf("%s: a holdoff of %g s, want %g", how, got, want)
		}
	}
	for i, set := range []func(){
		func() { env.Controls.SetHoldoff(30) },
		func() { post("/api/set", `{"control":"holdoff","value":30}`) },
		func() { post("/api/set", `{"control":"trig.holdoff","value":30}`) },
	} {
		how := []string{"the panel", "the page", "the page's trigger settings"}[i]
		set()
		is(how, 30)
		post("/api/setup", `{"op":"save","slot":3}`)
		env.Controls.SetHoldoff(0)
		post("/api/setup", `{"op":"recall","slot":3}`)
		is(how+", saved and recalled", 30)
		env.Controls.SetHoldoff(0)
	}
	env.Controls.SetHoldoff(60)
	is("60 s", 30)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/caps", http.NoBody))
	var caps struct {
		Trigger struct {
			HoldoffS [2]float64 `json:"holdoff_s"`
		} `json:"trigger"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &caps); err != nil || caps.Trigger.HoldoffS != [2]float64{0, 30} {
		t.Errorf("the page is told %v %v", caps.Trigger.HoldoffS, err)
	}
}
