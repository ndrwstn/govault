package ui

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/txchen/govault/cmd/govault/locales"
	"github.com/txchen/govault/internal/vaultcore/api"
	"github.com/txchen/govault/internal/vaultcore/export"
	"github.com/txchen/govault/internal/vaultcore/state"
)

func recordVault() *mockVaultService {
	svc := newMockVaultService(state.StatusUnlocked)
	for _, c := range []*state.Cipher{
		{ID: "bank", Type: api.CipherTypeBankAccount, Name: "Checking", BankAccount: &state.BankAccount{BankName: "Test Bank", AccountType: "Custom Type", Pin: " 0042 ", AccountNumber: "private-account", RoutingNumber: "private-route", BranchNumber: "private-branch", SwiftCode: "private-swift", IBAN: "private-iban"}},
		{ID: "license", Type: api.CipherTypeDriversLicense, Name: "License", DriversLicense: &state.DriversLicense{LicenseNumber: "private-license", IssuingAuthority: strings.Repeat("Long name ", 14)}},
		{ID: "passport", Type: api.CipherTypePassport, Name: "Passport", Passport: &state.Passport{PassportNumber: "private-passport", NationalIdentificationNumber: "private-id"}},
	} {
		svc.ciphers[c.ID] = c
		svc.order = append(svc.order, c.ID)
	}
	return svc
}

func TestRecordRepromptBoundToSelectionAndAccess(t *testing.T) {
	svc := recordVault()
	svc.ciphers["bank"].Reprompt = 1
	var copies atomic.Int32
	app, m, cx := startSecurityApp(t, svc, PlatformHooks{CopySecret: func(value string, ttl time.Duration) (bool, error) {
		if value != "private-account" || ttl <= 0 {
			t.Error("wrong secret clipboard parameters")
		}
		copies.Add(1)
		return true, nil
	}})
	selectBank := func() {
		app.Post(func() { m.SelectCipher(cx, "bank") })
		app.WaitFor("id:detail-accountNumber-reveal", time.Second)
		if app.Exists("text:private-account") {
			t.Fatal("secret already revealed")
		}
	}
	selectBank()
	app.Press("id:detail-accountNumber-reveal")
	verifyReprompt(app, m)
	app.WaitFor("text:private-account", time.Second)
	app.Post(m.ClearSelection)
	app.WaitUntil(time.Second, func() bool { return m.ActiveCipher.Get() == nil })
	selectBank()
	app.Press("id:detail-accountNumber-copy")
	app.WaitUntil(time.Second, func() bool { return m.Reprompt.Get().Open })
	if copies.Load() != 0 {
		t.Fatal("copied before reprompt")
	}
	stale := m.Reprompt.Get().OnAllow
	app.Post(func() { m.SelectCipher(cx, "license") })
	app.Settle()
	if m.Reprompt.Get().Open {
		t.Fatal("prompt survived item change")
	}
	app.Post(stale)
	app.Settle()
	selectBank()
	app.Press("id:detail-accountNumber-copy")
	app.WaitUntil(time.Second, func() bool { return m.Reprompt.Get().Open })
	svc.mu.Lock()
	svc.ciphers["bank"].HidePassword = true
	svc.mu.Unlock()
	verifyReprompt(app, m)
	if copies.Load() != 0 {
		t.Fatal("stale authorization copied a secret")
	}
	svc.mu.Lock()
	svc.ciphers["bank"].HidePassword = false
	svc.mu.Unlock()
	app.Press("id:detail-accountNumber-copy")
	verifyReprompt(app, m)
	app.WaitUntil(time.Second, func() bool { return copies.Load() == 1 })
	app.Press("id:detail-edit")
	app.WaitUntil(time.Second, func() bool { return m.Reprompt.Get().Open })
	if m.EditDraft.Get() != nil {
		t.Fatal("edit before reprompt")
	}
	verifyReprompt(app, m)
	app.WaitFor("id:editor-pin", time.Second)
	if got := cipherFromDraft(m.EditDraft.Get()).BankAccount; got.Pin != " 0042 " || got.AccountType != "Custom Type" {
		t.Fatal("editor changed original values")
	}
	app.Press("id:editor-cancel")
	app.WaitFor("id:detail-accountNumber-reveal", time.Second)
	app.Press("id:detail-accountNumber-reveal")
	verifyReprompt(app, m)
	app.WaitFor("text:private-account", time.Second)
	app.Post(m.Lock)
	app.WaitFor("id:lock-screen", time.Second)
	if app.Exists("text:private-account") || m.ActiveCipher.Get() != nil || m.EditDraft.Get() != nil {
		t.Fatal("secret survived lock")
	}
}

func TestRecordCloneRechecksAfterReprompt(t *testing.T) {
	svc := recordVault()
	svc.ciphers["bank"].Reprompt = 1
	app, m, cx := startSecurityApp(t, svc, PlatformHooks{})
	app.Post(func() { m.SelectCipher(cx, "bank") })
	app.WaitFor("id:detail-clone", time.Second)
	app.Press("id:detail-clone")
	app.WaitUntil(time.Second, func() bool { return m.Reprompt.Get().Open })
	online := m.SyncState.Get()
	app.Post(func() { m.SyncState.Set(SyncOffline) })
	verifyReprompt(app, m)
	if m.EditMode.Get() || m.EditDraft.Get() != nil {
		t.Fatal("clone opened after going offline")
	}
	app.Post(func() { m.SyncState.Set(online); m.CloneActive(cx) })
	app.WaitUntil(time.Second, func() bool { return m.Reprompt.Get().Open })
	app.Post(func() { m.StartCreateCipher(cx) })
	app.WaitUntil(time.Second, func() bool { return m.EditMode.Get() })
	draft := m.EditDraft.Get()
	verifyReprompt(app, m)
	if m.EditDraft.Get() != draft {
		t.Fatal("clone replaced an open draft")
	}
}

func TestHiddenRecordRows(t *testing.T) {
	svc := recordVault()
	svc.collections = []state.Collection{{ID: "restricted", HidePasswords: true}}
	svc.ciphers["bank"].CollectionIDs = []string{"restricted"}
	svc.ciphers["license"].HidePassword = true
	svc.ciphers["passport"].HidePassword = true
	app, m, cx := startSecurityApp(t, svc, PlatformHooks{CopySecret: func(string, time.Duration) (bool, error) { t.Error("hidden copy"); return false, nil }})
	for _, id := range []string{"bank", "license", "passport"} {
		app.Post(func() { m.SelectCipher(cx, id); m.StartEditCipher(cx) })
		for _, f := range svc.ciphers[id].RecordFields() {
			if !f.Secret {
				continue
			}
			row := "id:detail-" + f.Name
			app.WaitFor(row, time.Second)
			if app.Exists(row+"-copy") || app.Exists(row+"-reveal") || app.Exists("text:"+*f.Value) || m.EditMode.Get() {
				t.Errorf("hidden %s accessible", f.Name)
			}
		}
	}
}

func TestRecordLayoutAndLabels(t *testing.T) {
	svc := recordVault()
	app, m, cx := startSecurityApp(t, svc, PlatformHooks{})
	for _, lang := range Languages {
		app.Post(func() { m.SetLanguage(lang.Tag) })
		app.WaitUntil(time.Second, func() bool { return locales.TypePassport(cx) == locales.In(lang.Tag).TypePassport() })
		for _, id := range []string{"bank", "license", "passport"} {
			for _, f := range svc.ciphers[id].RecordFields() {
				label := diffFieldName(cx, export.DiffField(f.Name))
				if label == "" || label == f.Name || label == locales.CustomFields(cx) {
					t.Errorf("%s: missing %s", lang.Tag, f.Name)
				}
			}
		}
	}
	app.Post(func() { m.SetLanguage("en") })
	for _, width := range []core.Points{1100, 900} {
		app.Resize(width, 900)
		for _, tc := range []struct{ id, field string }{{"bank", "pin"}, {"license", "licenseNumber"}, {"passport", "nationalIdentificationNumber"}} {
			app.Post(func() { m.SelectCipher(cx, tc.id) })
			label := recordFieldLabel(cx, tc.field)
			for _, prefix := range []string{"detail-", "editor-"} {
				id := "id:" + prefix + tc.field
				app.WaitFor(id+"-reveal", time.Second)
				btn := app.Find(id + "-reveal")
				if btn.Props.Label != locales.RevealField(cx, label) {
					t.Errorf("%s: missing reveal label", id)
				}
				if bounds := btn.Bounds(); bounds.Origin.X < 0 || bounds.Origin.X+bounds.Size.Width > width || bounds.Size.Width < 20 {
					t.Errorf("%s: clipped reveal %v at %v", id, bounds, width)
				}
				if prefix == "detail-" {
					if w := app.Find("id:detail-title").Bounds().Size.Width; w < 160 {
						t.Errorf("detail title clipped to %v at %v", w, width)
					}
					if app.Find(id+"-copy").Props.Label != locales.CopyField(cx, label) {
						t.Errorf("%s: missing copy label", id)
					}
					app.Press("id:detail-edit")
				} else {
					if input := app.Find(id); !input.Input.Masked || input.Props.Label != label {
						t.Errorf("%s: expected labeled secure input", id)
					}
					app.Press(id + "-reveal")
					if app.Find(id).Input.Masked {
						t.Error("reveal failed")
					}
					app.Press("id:editor-cancel")
				}
			}
		}
	}
}
