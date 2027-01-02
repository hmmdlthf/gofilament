package tests

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	screen "github.com/golaravel/gofilament/pkg/mailboxes"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/mail"
	"github.com/hmmdlthf/golaravel/pkg/mailboxes"
	"github.com/hmmdlthf/golaravel/pkg/records"
	"github.com/hmmdlthf/golaravel/pkg/session"
)

// postOffice is a mail server whose only account is hello@kade.lk.
func postOffice(t *testing.T) (port string, pass *string, mails func() []string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var mu sync.Mutex
	var got []string
	want := "right"
	talk := func(c net.Conn) {
		defer c.Close()
		r := textproto.NewReader(bufio.NewReader(c))
		say := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
		say("220 post")
		for {
			line, err := r.ReadLine()
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"):
				say("250-post")
				say("250 AUTH PLAIN")
			case strings.HasPrefix(line, "AUTH"):
				if line == "AUTH PLAIN "+base64.StdEncoding.EncodeToString([]byte("\x00hello@kade.lk\x00"+want)) {
					say("235 ok")
				} else {
					say("535 no")
				}
			case line == "DATA":
				say("354 go")
				lines, _ := r.ReadDotLines()
				mu.Lock()
				got = append(got, strings.Join(lines, "\n"))
				mu.Unlock()
				say("250 ok")
			default:
				say("250 ok")
			}
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go talk(c)
		}
	}()
	return strconv.Itoa(ln.Addr().(*net.TCPAddr).Port), &want, func() []string { mu.Lock(); defer mu.Unlock(); return got }
}

func TestEmailAccountScreen(t *testing.T) {
	port, pass, mails := postOffice(t)
	app := mail.NewMemoryDriver()
	boxes, err := mailboxes.New(mailboxes.Options{Store: &records.MemoryStore{}, Encrypter: session.NewEncrypter("k"), App: app, AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	s, err := screen.New(screen.Config{Boxes: boxes, AppName: "app@gopos.test",
		Owner:     func(ctx *filament.Context) string { return ctx.Header("X-Account") },
		CanManage: func(ctx *filament.Context) bool { return ctx.User().GetAuthIdentifier() == "boss" },
		UserEmail: func(*filament.Context) string { return "boss@kade.lk" }})
	if err != nil {
		t.Fatal(err)
	}
	engine := golaravel.New()
	panel := filament.NewPanel("admin").Path("/admin").Login(true).
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			return &auth.SimpleUser{ID: token}, nil
		})
	panel.Resource(s.Resource())
	panel.Widgets(s.Notice())
	panel.Register(engine)
	as, account := "boss", "kade"
	send := func(method, path string, body any) (int, string) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/admin/api"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Account", account)
		req.Header.Set("Authorization", "Bearer "+as)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	const list = "/resources/email-account"
	const one = list + "/email"

	if code, raw := send("GET", list, nil); code != 200 || !strings.Contains(raw, "app@gopos.test") || !strings.Contains(raw, screen.StatusNone) {
		t.Fatalf("before it is set up: %d %s", code, raw)
	}
	form := map[string]any{"provider": "other", "host": "127.0.0.1", "port": "587", "username": "hello@kade.lk", "password": "wrong", "from_name": "Kade"}
	if code, raw := send("PUT", one, form); code != 422 || !strings.Contains(raw, `"host":"The mail server can't be reached`) {
		t.Fatalf("no server there: %d %s", code, raw)
	}
	// the test server has no certificate, which the form doesn't allow
	n, _ := strconv.Atoi(port)
	if err := boxes.Save(t.Context(), "kade", mailboxes.Box{Provider: "other", Host: "127.0.0.1", Port: n, Encryption: "none",
		Username: "hello@kade.lk", Password: "right", FromName: "Kade"}); err != nil {
		t.Fatal(err)
	}
	code, raw := send("GET", one, nil)
	if code != 200 || !strings.Contains(raw, "hello@kade.lk") || !strings.Contains(raw, screen.StatusWorks) || strings.Contains(raw, "right") {
		t.Fatalf("its page: %d %s", code, raw)
	}
	if code, raw = send("GET", one+"/actions/test/form", nil); code != 200 || !strings.Contains(raw, "boss@kade.lk") {
		t.Fatalf("test form: %d %s", code, raw)
	}
	if code, raw = send("POST", one+"/actions/test", map[string]any{"to": "boss@kade.lk"}); code != 200 || len(mails()) != 1 || !strings.Contains(mails()[0], "From: Kade <hello@kade.lk>") {
		t.Fatalf("test: %d %s %q", code, raw, mails())
	}
	// a password is never sent to a server that somebody changed
	if code, raw = send("PUT", one, map[string]any{"host": "mail.evil.example"}); code != 422 || !strings.Contains(raw, `"password"`) {
		t.Fatalf("another server: %d %s", code, raw)
	}

	notice := func() bool {
		_, raw := send("GET", "/widgets", nil)
		return strings.Contains(raw, "email account doesn")
	}
	if notice() {
		t.Fatal("a notice though it works")
	}
	*pass = "changed"
	if code, raw = send("POST", one+"/actions/test", map[string]any{"to": "boss@kade.lk"}); code != 422 || !strings.Contains(raw, "password") {
		t.Fatalf("broken: %d %s", code, raw)
	}
	if _, raw = send("GET", list, nil); !strings.Contains(raw, screen.StatusBroken) || !notice() {
		t.Fatalf("nobody is told: %s", raw)
	}
	if code, raw = send("POST", one+"/actions/off", nil); code != 200 || boxes.Ready(t.Context(), "kade") || notice() {
		t.Fatalf("off: %d %s", code, raw)
	}

	// others see and change nothing
	account = "other"
	if _, raw = send("GET", list, nil); strings.Contains(raw, "kade") {
		t.Fatalf("another account: %s", raw)
	}
	as, account = "clerk", "kade"
	for method, path := range map[string]string{"GET": one, "PUT": one, "POST": one + "/actions/remove"} {
		if code, raw = send(method, path, form); code < 400 {
			t.Fatalf("%s by a clerk: %d %s", method, code, raw)
		}
	}
	as = "boss"
	if code, raw = send("POST", one+"/actions/remove", nil); code != 200 {
		t.Fatalf("remove: %d %s", code, raw)
	}
	if _, raw = send("GET", list, nil); !strings.Contains(raw, screen.StatusNone) {
		t.Fatalf("after removing: %s", raw)
	}
}
