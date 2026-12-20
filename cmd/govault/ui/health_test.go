package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/txchen/govault/internal/vaultcore/api"
	"github.com/txchen/govault/internal/vaultcore/state"
)

func TestExpiredCardIndicator(t *testing.T) {
	svc := newMockVaultService(state.StatusUnlocked)
	for id, year := range map[string]string{"Old card": "2001", "Valid card": "9999"} {
		svc.ciphers[id] = &state.Cipher{ID: id, Type: api.CipherTypeCard, Name: id, Card: &state.Card{ExpMonth: "1", ExpYear: year}}
		svc.order = append(svc.order, id)
	}
	app, m := startVaultDesktopApp(t, svc)
	const icon = "id:vault-row-expired-card"
	app.WaitFor(icon, 2*time.Second)
	app.Find("label:Old card · Expired card >> " + icon)
	app.Find("id:vault-row >> text:Valid card")
	app.Find("id:vault-row >> text:GitHub")
	if n := len(app.Query(icon)); n != 1 {
		t.Fatalf("%d rows marked expired, want only the old card", n)
	}
	if label := app.Find(icon).Props.Label; label != "Expired card" {
		t.Fatalf("expiry icon label = %q", label)
	}
	app.Hover(icon)
	app.Advance(600 * time.Millisecond)
	app.WaitFor("text:Expired card", time.Second)
	app.HoverOut()

	app.Press("id:vault-row >> text:Old card")
	app.WaitFor("id:detail-view >> text:Expired card", 2*time.Second)
	app.Press("id:vault-row >> text:Valid card")
	app.WaitFor("id:detail-view >> text:Valid card", 2*time.Second)
	if app.Exists("id:detail-view >> text:Expired card") {
		t.Fatal("valid card marked expired in detail")
	}

	app.Post(func() {
		svc.ciphers["Old card"].Card.ExpYear = "9999"
		m.RefreshVaultData()
	})
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists(icon) })
	app.Find("id:vault-row >> text:Old card")
}

func TestWeakPasswordHint(t *testing.T) {
	for _, tc := range []struct {
		name, password           string
		hideItem, hideCollection bool
		reprompt                 int
		want                     bool
	}{
		{name: "weak", password: "Summer2024!", want: true},
		{name: "strong", password: "x7#Kq9!vLm2@Pz4w&Rt8"},
		{name: "empty"},
		{name: "hidden by item", password: "admin", hideItem: true},
		{name: "hidden by collection", password: "admin", hideCollection: true},
		{name: "reprompt", password: "admin", reprompt: 1, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newMockVaultService(state.StatusUnlocked)
			c := svc.ciphers["c-github"]
			c.Login.Password, c.HidePassword, c.Reprompt = tc.password, tc.hideItem, tc.reprompt
			if tc.hideCollection {
				org := "org"
				c.OrganizationID = &org
				c.CollectionIDs = []string{"shared"}
				svc.collections = []state.Collection{{ID: "shared", OrganizationID: org, Name: "Shared", HidePasswords: true}}
			}
			app, m, root := startSecurityApp(t, svc, PlatformHooks{})
			app.Post(func() { m.SelectCipher(root, c.ID) })
			app.WaitFor("id:detail-view >> text:GitHub", 2*time.Second)
			if got := app.Exists("id:detail-view >> text:Weak password"); got != tc.want {
				t.Fatalf("weak password hint = %v, want %v", got, tc.want)
			}
			if tc.hideItem || tc.hideCollection {
				app.Find("id:detail-view >> text:Hidden by your organization")
			}
			if tc.reprompt == 1 {
				app.Press("id:detail-reveal-pw")
				app.WaitUntil(2*time.Second, func() bool { return m.Reprompt.Get().Open })
				if m.RevealPW.Get() || app.Exists("id:detail-view >> text:admin") {
					t.Fatal("password revealed before verification")
				}
			}
		})
	}
}

func TestHealthViewCountsAndOpensFlaggedItem(t *testing.T) {
	svc := newMockVaultService(state.StatusUnlocked)
	add := func(c *state.Cipher) {
		svc.ciphers[c.ID] = c
		svc.order = append(svc.order, c.ID)
	}
	add(&state.Cipher{ID: "c-gitlab", Type: api.CipherTypeLogin, Name: "GitLab", Login: &state.Login{Password: "gh-secret-password"}})
	add(&state.Cipher{ID: "c-router", Type: api.CipherTypeLogin, Name: "Router", Login: &state.Login{Password: "admin", URIs: []state.LoginURI{{URI: "http://router.example.net"}}}})
	add(&state.Cipher{ID: "c-old-card", Type: api.CipherTypeCard, Name: "Old Card", Card: &state.Card{ExpMonth: "1", ExpYear: "2020"}})

	var model *AppModel
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		model = NewAppModel(cx, svc, PlatformHooks{})
		model.MainWinVisible.Set(true)
		model.RefreshVaultData()
		return MainWindowView(cx, model)
	}, nsgotest.Size(1100, 900))

	app.WaitFor("id:sidebar-health >> text:5", 2*time.Second)
	app.Press("id:sidebar-health")
	app.WaitFor("id:health-view", 2*time.Second)
	for id, want := range map[string]string{"reused": "2", "weak": "1", "cards": "1", "unsecured": "1"} {
		app.Find("id:health-count-" + id + " >> text:" + want)
	}
	app.Find("id:health-view >> text:Expired 01/2020")
	if app.Exists("id:health-view >> text:gh-secret-password") {
		t.Fatal("health view shows a raw password")
	}

	app.Press("id:health-view >> text:Router >> nth=0")
	app.WaitUntil(2*time.Second, func() bool { c := model.ActiveCipher.Get(); return c != nil && c.ID == "c-router" })
	app.WaitFor("id:detail-view >> text:Router", 2*time.Second)
	if model.Route.Get() != RouteVault || model.SelectedID.Get() != "c-router" {
		t.Fatalf("route=%v selected=%q", model.Route.Get(), model.SelectedID.Get())
	}

	app.Post(func() {
		svc.ciphers["c-router"].Login.Password = "x7#Kq9!vLm2@Pz4w&Rt8"
		svc.ciphers["c-router"].Login.URIs = nil
		svc.ciphers["c-gitlab"].Login.Password = "Unique-Strong-Pass-123!"
		svc.ciphers["c-old-card"].DeletedDate = &time.Time{}
		model.RefreshVaultData()
		model.Route.Set(RouteHealth)
	})
	app.WaitFor("id:health-all-clear", 2*time.Second)
	if app.Exists("id:sidebar-health-badge") {
		t.Fatal("badge shown with no issues")
	}
}
