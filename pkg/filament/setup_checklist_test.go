package filament

import (
	"bytes"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/storage"

	"github.com/golaravel/gofilament/pkg/forms"
)

type setupShop struct {
	phone, bank, logo string
	mayEdit           bool
	fail              error
}

func (s *setupShop) checklist() *SetupChecklist {
	one := func(p *string, name string) (func(*Context) (map[string]any, error), func(*Context) (bool, error), func(*Context, map[string]any) error) {
		return func(*Context) (map[string]any, error) { return map[string]any{name: *p}, nil },
			func(*Context) (bool, error) { return *p != "", s.fail },
			func(_ *Context, d map[string]any) error { *p, _ = d[name].(string); return nil }
	}
	step := func(key string, p *string, field forms.Component) *SetupStep {
		load, done, save := one(p, key)
		return NewSetupStep(key, key).Form(field).Load(load).Done(done).Save(save)
	}
	return NewSetupChecklist("profile", "Shop profile").Steps(
		step("phone", &s.phone, forms.TextInput("phone").Label("Phone").Required().MaxLength(12)),
		step("bank", &s.bank, forms.TextInput("bank")).Optional(),
		step("logo", &s.logo, forms.FileUpload("logo").Disk("setup-test").Directory("logos").AcceptedFileTypes("text/plain")).
			Visible(func(*Context) bool { return s.mayEdit }),
	)
}

func setupServe(t *testing.T, list *SetupChecklist, change ...func(*Panel)) func(method, path, contentType, body string) (int, map[string]any) {
	t.Helper()
	app := golaravel.New()
	p := NewPanel("app").Path("/app").Engine(EngineFlutter)
	p.Page(list)
	for _, fn := range change {
		fn(p)
	}
	p.Widgets(list.Widget().Heading("Complete it"))
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return func(method, path, contentType, body string) (int, map[string]any) {
		r := httptest.NewRequest(method, "/app/api"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
}

func TestSetupChecklist(t *testing.T) {
	storage.RegisterDisk("setup-test", storage.NewMemoryDriver())
	shop := &setupShop{mayEdit: true}
	do := setupServe(t, shop.checklist())
	const js = "application/json"
	notice := func() map[string]any {
		_, out := do("GET", "/widgets", js, "")
		list, _ := out["widgets"].([]any)
		for _, w := range list {
			if m := w.(map[string]any); m["type"] == "setup" {
				return m
			}
		}
		return nil
	}

	code, out := do("GET", "/setup/profile", js, "")
	if code != 200 || out["percent"] != 0.0 || out["total"] != 2.0 || len(out["steps"].([]any)) != 3 {
		t.Fatalf("state: %d %v", code, out)
	}
	if n := notice(); n == nil || n["heading"] != "Complete it" || n["page"] != "profile" {
		t.Fatalf("notice: %v", n)
	}

	// a required value may not be empty or left out
	for _, body := range []string{`{"phone":""}`, `{}`, `{"phone":"0123456789012"}`} {
		code, out = do("POST", "/setup/profile/steps/phone", js, body)
		if errs, _ := out["errors"].(map[string]any); code != 422 || errs["phone"] == nil || shop.phone != "" {
			t.Errorf("%s: %d %v", body, code, out)
		}
	}
	code, out = do("POST", "/setup/profile/steps/phone", js, `{"phone":"0771234567","bank":"x"}`)
	if code != 200 || out["percent"] != 50.0 || shop.phone != "0771234567" || shop.bank != "" {
		t.Errorf("save: %d %v", code, out)
	}
	code, out = do("GET", "/setup/profile/steps/phone/form", js, "")
	if code != 200 || out["state"].(map[string]any)["phone"] != "0771234567" {
		t.Errorf("form: %d %v", code, out)
	}
	if code, _ = do("GET", "/setup/profile/steps/nope/form", js, ""); code != 404 {
		t.Errorf("unknown step: %d", code)
	}

	// a file waits in the temporary area until its step is saved
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="logo.txt"`}, "Content-Type": {"text/plain"}})
	_, _ = part.Write([]byte("hello logo"))
	_ = mw.Close()
	code, out = do("POST", "/setup/profile/steps/logo/uploads?field=logo", mw.FormDataContentType(), buf.String())
	if code != 201 {
		t.Fatalf("upload: %d %v", code, out)
	}
	body, _ := json.Marshal(map[string]any{"logo": out["value"]})
	code, out = do("POST", "/setup/profile/steps/logo", js, string(body))
	if code != 200 || out["percent"] != 100.0 || !strings.HasPrefix(shop.logo, "logos/") || !storage.Disk("setup-test").Exists(shop.logo) {
		t.Errorf("save logo: %d %v %q", code, out, shop.logo)
	}
	// a path that isn't this step's own file is refused
	if code, _ = do("POST", "/setup/profile/steps/logo", js, `{"logo":"other/secret.txt"}`); code != 422 {
		t.Errorf("foreign file: %d", code)
	}

	// nothing required is missing: the notice is gone, the page stays
	if n := notice(); n != nil {
		t.Errorf("notice when complete: %v", n)
	}
	if code, _ = do("GET", "/setup/profile", js, ""); code != 200 {
		t.Errorf("page when complete: %d", code)
	}
}

func TestSetupChecklistHidesSteps(t *testing.T) {
	shop := &setupShop{}
	do := setupServe(t, shop.checklist())
	if _, out := do("GET", "/setup/profile", "", ""); len(out["steps"].([]any)) != 2 {
		t.Errorf("steps: %v", out)
	}
	if code, _ := do("POST", "/setup/profile/steps/logo", "application/json", `{"logo":""}`); code != 404 {
		t.Errorf("saving a hidden step: %d", code)
	}
	if code, _ := do("POST", "/setup/profile/steps/logo/uploads?field=logo", "", ""); code != 404 {
		t.Errorf("uploading to a hidden step: %d", code)
	}

	// no step to see: no page and no notice
	none := NewSetupChecklist("none", "None").Steps(NewSetupStep("a", "A").Visible(func(*Context) bool { return false }))
	if code, _ := setupServe(t, none)("GET", "/setup/none", "", ""); code != http.StatusForbidden {
		t.Errorf("page without steps: %d", code)
	}

	// what can't be read is an error on the page, and no notice
	shop.fail = errors.New("db down")
	if code, _ := do("GET", "/setup/profile", "", ""); code != 500 {
		t.Errorf("unreadable: %d", code)
	}
	if _, out := do("GET", "/widgets", "", ""); out["widgets"] != nil && len(out["widgets"].([]any)) != 0 {
		t.Errorf("notice when unreadable: %v", out)
	}
}

// With Panel.ScreenAccess, only users who may change the screen can use it.
func TestSetupChecklistScreenAccess(t *testing.T) {
	for level, want := range map[ScreenLevel]int{ScreenHidden: 403, ScreenReadOnly: 403, ScreenFull: 200} {
		shop := &setupShop{}
		do := setupServe(t, shop.checklist(), func(p *Panel) {
			p.ScreenAccess(func(*Context, string) ScreenLevel { return level })
		})
		if code, _ := do("GET", "/setup/profile", "", ""); code != want {
			t.Errorf("level %v, page: %d, want %d", level, code, want)
		}
		_, out := do("GET", "/widgets", "", "")
		if list, _ := out["widgets"].([]any); (len(list) > 0) != (level == ScreenFull) {
			t.Errorf("level %v, notice: %v", level, list)
		}
	}
}

func TestSetupStepLink(t *testing.T) {
	signed := false
	do := setupServe(t, NewSetupChecklist("profile", "Profile").Steps(
		NewSetupStep("agreement", "Agreement").
			Link(func(*Context) (string, string, error) { return "Read and sign", "https://shop.test/sign?x=1", nil }).
			Done(func(*Context) (bool, error) { return signed, nil })))
	step := func() map[string]any {
		code, out := do("GET", "/setup/profile", "application/json", "")
		if code != 200 {
			t.Fatalf("state: %d %v", code, out)
		}
		return out["steps"].([]any)[0].(map[string]any)
	}
	s := step()
	link, _ := s["link"].(map[string]any)
	if s["done"] != false || link["label"] != "Read and sign" || link["url"] != "https://shop.test/sign?x=1" {
		t.Fatalf("step: %v", s)
	}
	// it is done on the other page only
	if code, _ := do("POST", "/setup/profile/steps/agreement", "application/json", `{}`); code != 403 {
		t.Fatalf("saving a linked step: %d", code)
	}
	if signed = true; step()["done"] != true {
		t.Fatal("the step is done once it is signed")
	}
}
