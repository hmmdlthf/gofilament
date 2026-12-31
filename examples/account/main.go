// Command account is a small panel for looking at the account menu, Your
// account and Settings, by hand and with examples/account/check.mjs. Nothing
// is stored: a restart forgets it.
//
//	go run ./examples/account          # http://localhost:8098/app  (ann@example.com / secret-pass)
//	PORT=8098 node examples/account/check.mjs [folder for pictures]
package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/hash"
	"github.com/hmmdlthf/golaravel/pkg/session"
)

func main() {
	h, err := hash.Make("secret-pass")
	if err != nil {
		log.Fatal(err)
	}
	const id = "ann@example.com"
	name, email, secret, codes := "Ann Lee", id, "", []string(nil)
	user := func(login string) (auth.Authenticatable, error) {
		if login != id {
			return nil, errors.New("not found")
		}
		return &filament.PanelUser{ID: "1", Login: id, Name: name, Email: email, Role: "store_manager"}, nil
	}
	type Ctx = filament.Context
	type User = auth.Authenticatable
	p := filament.NewPanel("app").Path("/app").BrandName("Corner Shop").Login().Profile().
		Locales("en", "ar").
		BrowserTabs().
		AuthValidator(func(ctx *Ctx, login, pw string) (User, string, error) {
			if login == id && hash.Check(pw, h) {
				u, err := user(id)
				return u, "", err
			}
			return nil, "", errors.New("wrong email address or password")
		}).
		Sessions(session.NewManager(session.Config{SecretKey: "only-for-this-example"}), func(ctx *Ctx, login string) (User, error) { return user(login) }).
		Accounts(filament.Accounts{
			Profile:             func(*Ctx, User) (string, string, error) { return name, email, nil },
			UpdateProfile:       func(_ *Ctx, _ User, n, e string) error { name, email = n, e; return nil },
			PasswordHash:        func(*Ctx, User) (string, error) { return h, nil },
			UpdatePassword:      func(_ *Ctx, _ User, to string) error { h = to; return nil },
			TwoFactorSecret:     func(*Ctx, User) (string, error) { return secret, nil },
			SaveTwoFactorSecret: func(_ *Ctx, _ User, s string) error { secret = s; return nil },
			RecoveryCodes:       func(*Ctx, User) ([]string, error) { return codes, nil },
			SaveRecoveryCodes:   func(_ *Ctx, _ User, c []string) error { codes = c; return nil },
		}).
		UserMenu(func(m *filament.UserMenu) { m.Item("My signature", "/signature").Icon("pencil") }).
		Pages(
			filament.NewPage("notes", "Notes").Content(func(*Ctx) (string, error) { return `<input id="draft" class="form-control">`, nil }),
			filament.NewPage("signature", "My signature").HiddenFromNavigation().Content(func(*Ctx) (string, error) { return `<p>Sign here.</p>`, nil }),
		)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8098"
	}
	fmt.Println("http://localhost:" + port + "/app")
	log.Fatal(http.ListenAndServe(":"+port, app))
}
