package pcbuildapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func call(t *testing.T, r http.Handler, user, method, path, body string, status int, into any) string {
	t.Helper()
	q := httptest.NewRequest(method, path, strings.NewReader(body))
	q.Header.Set("X-User", user)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, q)
	if w.Code != status {
		t.Fatalf("%s %s %s: %d, want %d: %s", user, method, path, w.Code, status, w.Body)
	}
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			t.Fatal(err, w.Body)
		}
	}
	return w.Body.String()
}

var shop = []Part{
	{ID: "cpu5", Kind: "cpu", Name: "CPU 5", Price: 20000, Specs: map[string]string{"socket": "AM5", "watts": "120 W"}},
	{ID: "cpu4", Kind: "cpu", Name: "CPU 4", Price: 10000, Specs: map[string]string{"socket": "AM4", "watts": "65"}},
	{ID: "board5", Kind: "board", Name: "Board 5", Price: 15000, Specs: map[string]string{"socket": "am5", "ram": "DDR5", "form": "ATX", "ram_slots": "4"}},
	{ID: "board?", Kind: "board", Name: "Board ?", Price: 1},
	{ID: "ram5", Kind: "ram", Name: "RAM 5", Price: 9000, Specs: map[string]string{"type": "DDR5", "modules": "2"}},
	{ID: "ram4", Kind: "ram", Name: "RAM 4", Price: 5000, Specs: map[string]string{"type": "DDR4"}},
	{ID: "gpu", Kind: "gpu", Name: "GPU", Price: 50000, Specs: map[string]string{"length": "320.5 mm", "watts": "300"}},
	{ID: "small", Kind: "case", Name: "Small", Price: 4000, Specs: map[string]string{"forms": "Mini-ITX, Micro-ATX", "gpu_length": "300"}},
	{ID: "big", Kind: "case", Name: "Big", Price: 6000, Specs: map[string]string{"forms": "Micro-ATX, ATX", "gpu_length": "400 mm"}},
	{ID: "psu500", Kind: "psu", Name: "500", Price: 4000, Specs: map[string]string{"watts": "500"}},
	{ID: "psu750", Kind: "psu", Name: "750", Price: 7000, Specs: map[string]string{"watts": "750"}},
}

func TestPCBuild(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if New(Config{Router: r}).Init() == nil {
		t.Error("starts without Parts")
	}
	fail := false
	if err := New(Config{Router: r, Parts: func(_ context.Context, kind string) (parts []Part, err error) {
		for _, part := range shop {
			if kind == "" || part.Kind == kind {
				parts = append(parts, part)
			}
		}
		if fail {
			err = errors.New("database down")
		}
		return parts, err
	}}).Init(); err != nil {
		t.Fatal(err)
	}
	check := func(parts, want string, ok bool) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"parts": strings.Fields(parts)})
		text := call(t, r, "", "POST", "/api/pcbuild/check", string(body), 200, nil)
		if !strings.Contains(text, want) || strings.Contains(text, `"ok":true`) != ok {
			t.Errorf("%s: %s", parts, text)
		}
	}
	check("", `"problems":[]`, true)
	check("cpu5 board5 ram5 ram5 gpu big psu750", `"problems":[]`, true)
	check("cpu5 board5 ram5 ram5 gpu big psu750", `"price":116000`, true)
	check("cpu5 board5 ram5 ram5 gpu big psu750", `"watts":546`, true)
	check("cpu4 board5", "processor does not fit", false)
	check("board5 ram4", "wrong type", false)
	check("board5 ram5 ram5 ram5", "only 4 memory slots", false)
	check("board5 small", "too big for the case", false)
	check("gpu small", "too long", false)
	check("cpu5 gpu psu500", "take 546 W", false)
	check("cpu5 cpu5", "only one cpu", false)
	check("cpu5 board?", "ask us", true)
	check("cpu5 gone", `"missing":["gone"]`, false)

	var boards []struct {
		ID       string
		Fits     bool
		Problems []Problem
	}
	call(t, r, "", "GET", "/api/pcbuild/parts?kind=board&with=cpu4&with=ram5", "", 200, &boards)
	if len(boards) != 2 || boards[0].Fits || !boards[1].Fits || len(boards[1].Problems) == 0 {
		t.Errorf("%+v", boards)
	}
	var cards []struct{ Fits bool }
	call(t, r, "", "GET", "/api/pcbuild/parts?kind=gpu&with=psu500&with=cpu5&with=board%3F", "", 200, &cards)
	if len(cards) != 1 || cards[0].Fits {
		t.Error("another problem hides the weak power supply: ", cards)
	}
	call(t, r, "", "GET", "/api/pcbuild/parts", "", 400, nil)
	call(t, r, "", "POST", "/api/pcbuild/check", `{"parts":["`+strings.Repeat(`a","`, 31)+`"]}`, 400, nil)
	fail = true
	if text := call(t, r, "", "GET", "/api/pcbuild/parts?kind=cpu", "", 500, nil); strings.Contains(text, "database") {
		t.Error(text)
	}
}
