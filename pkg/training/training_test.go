package training_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/records"
	lessons "github.com/hmmdlthf/golaravel/pkg/training"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/training"
)

func TestTraining(t *testing.T) {
	finished := []string{}
	s, err := training.New(training.Config{
		Training: lessons.New(&records.MemoryStore{}),
		Lessons: []lessons.Lesson{
			{ID: "till", Title: "The till of {app}", Minutes: 3, Parts: []lessons.Part{{Title: "Scan", Text: "{app} scans."}},
				Questions: []lessons.Question{{ID: "pay", Ask: "How do they pay?", Options: []string{"Cash", "Any way"}, Right: 1, Why: "Cards work too."}}},
			{ID: "stock", Title: "Stock", Parts: []lessons.Part{{Title: "Count", Text: "Count it."}}},
			{ID: "more", Title: "More", Parts: []lessons.Part{{Title: "More", Text: "More."}}, Optional: true},
		},
		Owner:  func(*filament.Context) string { return "acme" },
		CanSee: func(ctx *filament.Context) bool { return ctx.User().GetAuthIdentifier() != "3" },
		Values: func(*filament.Context) map[string]string { return map[string]string{"app": "Acme"} },
		OnFinished: func(_ *filament.Context, owner, learner string) error {
			finished = append(finished, owner+"/"+learner)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := filament.NewPanel("shop").Path("/p").TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
		return &filament.PanelUser{ID: token, Login: token}, nil
	})
	s.Screens(p)
	p.Widgets(s.Progress("Your training"))
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	do := func(user, method, path string, body map[string]any, code int, words ...string) string {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "http://example.com/p/api/resources/training"+path, strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+user)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		out := rec.Body.String()
		if rec.Code != code {
			t.Fatalf("%s %s as %s: %d, want %d: %s", method, path, user, rec.Code, code, out)
		}
		for _, w := range words {
			if !strings.Contains(out, w) {
				t.Errorf("%s %s: no %q in %s", method, path, w, out)
			}
		}
		return out
	}
	if out := do("1", "GET", "", nil, 200, "1. The till of Acme", "3 min", "To do", "Extra"); strings.Contains(out, "Cards work too") || strings.Contains(out, "Right") {
		t.Error("the answers are in the list", out)
	}
	do("1", "GET", "/till", nil, 200, "Acme scans.")
	do("1", "GET", "/till/actions/answer-till/form", nil, 200, "How do they pay?", "Any way")
	do("1", "POST", "/till/actions/answer-till", map[string]any{}, 422, "Choose an answer.")
	do("1", "POST", "/till/actions/answer-till", map[string]any{"q_pay": "0"}, 422, "Not quite. Cards work too.")
	if code := do("1", "GET", "", nil, 200); strings.Contains(code, training.StateDone) {
		t.Error("a wrong answer finished the lesson")
	}
	do("1", "POST", "/till/actions/answer-till", map[string]any{"q_pay": "1"}, 200, "Well done")
	if len(finished) != 0 {
		t.Error("one lesson is not the training", finished)
	}
	do("1", "POST", "/stock/actions/read", nil, 200)
	if len(finished) != 1 || finished[0] != "acme/1" {
		t.Error("finished", finished)
	}
	do("1", "GET", "", nil, 200, training.StateDone)
	if out := do("2", "GET", "", nil, 200); strings.Contains(out, training.StateDone) {
		t.Error("someone else's progress", out)
	}
	do("3", "GET", "", nil, 403)

	if _, err := training.New(training.Config{Training: lessons.New(&records.MemoryStore{}), Owner: func(*filament.Context) string { return "" },
		Lessons: []lessons.Lesson{{ID: "x"}}}); err == nil {
		t.Error("an empty lesson is accepted")
	}
}

// Lessons that are only known when someone looks come after the fixed ones
// and count with them.
func TestMore(t *testing.T) {
	finished := 0
	more := []lessons.Lesson{{ID: "ours", Title: "Our cakes", Parts: []lessons.Part{{Title: "Cakes", Text: "Fresh."}},
		Questions: []lessons.Question{{ID: "q", Ask: "Fresh?", Options: []string{"Yes", "No"}}}}}
	s, err := training.New(training.Config{Training: lessons.New(&records.MemoryStore{}),
		Lessons:    []lessons.Lesson{{ID: "start", Title: "Start", Parts: []lessons.Part{{Title: "A", Text: "B"}}}},
		More:       func(*filament.Context) ([]lessons.Lesson, error) { return more, nil },
		Owner:      func(*filament.Context) string { return "acme" },
		OnFinished: func(*filament.Context, string, string) error { finished++; return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	p := filament.NewPanel("shop").Path("/p").TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
		return &filament.PanelUser{ID: token, Login: token}, nil
	})
	s.Screens(p)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	do := func(method, path string) string {
		req := httptest.NewRequest(method, "http://example.com/p/api/resources/training"+path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer 1")
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if out := do("GET", ""); !strings.Contains(out, "1. Start") || !strings.Contains(out, "2. Our cakes") {
		t.Error(out)
	}
	do("POST", "/start/actions/read")
	if finished != 0 {
		t.Error("finished with one of two lessons")
	}
	do("POST", "/ours/actions/read")
	if finished != 1 {
		t.Error("not finished with both")
	}
	more = append(more, lessons.Lesson{ID: "start", Title: "Twice", Parts: more[0].Parts})
	if _, err := training.New(training.Config{Training: lessons.New(&records.MemoryStore{}), Owner: func(*filament.Context) string { return "" }}); err == nil {
		t.Error("no lessons at all")
	}
}
