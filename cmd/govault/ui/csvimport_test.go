package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/txchen/govault/cmd/govault/locales"
	"github.com/txchen/govault/internal/vaultcore/export"
	"github.com/txchen/govault/internal/vaultcore/state"
)

const csvImportSample = "folder,favorite,type,name,notes,fields,reprompt,archivedDate,login_uri,login_username,login_password,login_totp\r\n" +
	"Work,1,login,GitHub,,,0,,https://github.com,alice@work.example.com,csv-secret,\r\n" +
	"Work,,note,Scratch,,,0,,,,,\r\n"

func TestCSVImportReviewAndApply(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.csv")
	if err := os.WriteFile(path, []byte(csvImportSample), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newMockVaultService(state.StatusUnlocked)
	app, m, _ := startSecurityApp(t, svc, PlatformHooks{})
	app.PickFiles = func(nsgotest.FilePick) []core.File {
		return []core.File{{Name: "vault.csv", Path: path}}
	}
	app.Post(func() { m.StartImport(m.Scope) })
	app.WaitFor("id:import-view", 2*time.Second)

	sess := m.ImportSession.Get()
	if sess == nil || len(sess.Plan.Entries) != 2 {
		t.Fatalf("session = %+v", sess)
	}
	for _, e := range sess.Plan.Entries {
		if e.Class != export.ClassNew || e.Action != export.ActionCreate {
			t.Fatalf("entry %s = class %v action %v, want new/create", e.Item.Name, e.Class, e.Action)
		}
	}
	if sess.Plan.Entries[0].FolderName != "Work" {
		t.Fatalf("folder name = %q", sess.Plan.Entries[0].FolderName)
	}

	app.Post(func() { m.ApplyImport() })
	app.WaitUntil(2*time.Second, func() bool { return m.ImportSession.Get() == nil })

	svc.mu.RLock()
	defer svc.mu.RUnlock()
	var login *state.Cipher
	note := false
	for _, c := range svc.ciphers {
		if c.Login != nil && c.Login.Username == "alice@work.example.com" {
			login = c
		}
		if c.Name == "Scratch" && c.SecureNote != nil {
			note = true
		}
	}
	if login == nil || login.Login.Password != "csv-secret" {
		t.Fatalf("imported login = %+v", login)
	}
	if login.FolderID == nil {
		t.Fatal("imported login has no folder")
	}
	var folder *state.Folder
	for i := range svc.folders {
		if svc.folders[i].ID == *login.FolderID {
			folder = &svc.folders[i]
		}
	}
	if folder == nil || folder.Name != "Work" {
		t.Fatalf("folder = %+v", folder)
	}
	if !note {
		t.Fatal("imported note missing")
	}
}

func TestCSVImportCannotOverwriteOrCreateUnsupportedItems(t *testing.T) {
	svc := newMockVaultService(state.StatusUnlocked)
	original := svc.ciphers["c-github"]
	original.Login.Username = "alice@work.example.com"
	original.Fields = []state.CustomField{{Name: "PIN", Type: 1, Value: "1234"}}
	never := 5
	original.Login.URIs[0].Match = &never
	app, m, _ := startSecurityApp(t, svc, PlatformHooks{})
	data := csvImportSample + "Work,,card,Card,,,0,,,,,\r\n"
	app.Post(func() { m.receiveBackup("vault.CSV", []byte(data)) })
	app.WaitFor("id:import-view", 2*time.Second)

	p := m.ImportSession.Get().Plan
	if c := p.Counts(); c.Conflicts != 1 || c.Skip != 2 || c.Create != 1 || c.Update != 0 {
		t.Fatalf("review counts = %+v", c)
	}
	if got := p.Entries[0].Allowed(); !slices.Equal(got, []export.Action{export.ActionSkip, export.ActionCreate}) {
		t.Fatalf("conflict actions = %v", got)
	}
	if got := app.Find("id:import-note-0").Text; !strings.Contains(got, locales.In("en").ImportCannotUpdateCSV()) {
		t.Fatalf("CSV conflict notice = %q", got)
	}
	if app.Enabled("id:import-update-conflicts") {
		t.Fatal("bulk update enabled for CSV")
	}
	if e := p.Entries[2]; !e.Unsupported || !slices.Equal(e.Allowed(), []export.Action{export.ActionSkip}) {
		t.Fatal("card not marked skip-only")
	}
	if got := app.Find("id:import-note-2").Text; got != locales.In("en").ImportUnsupported() {
		t.Fatalf("unsupported item notice = %q", got)
	}
	app.Post(func() {
		m.SetImportAction(0, export.ActionUpdate)
		m.BatchImport(export.ClassConflict, export.ActionUpdate)
		m.BatchImport(export.ClassNew, export.ActionCreate)
		m.ApplyImport()
	})
	app.WaitUntil(2*time.Second, func() bool { return m.ImportSession.Get() == nil })
	got, err := svc.GetCipher(original.ID)
	if err != nil || got.Login.Password != "gh-secret-password" || len(got.Fields) != 1 || got.Fields[0].Type != 1 {
		t.Fatal("CSV overwrote existing login")
	}
	if mode := got.Login.URIs[0].Match; mode == nil || *mode != never {
		t.Fatal("CSV changed URI matching")
	}
	if svc.creates != 1 {
		t.Fatalf("created %d items, want only the note", svc.creates)
	}
}

func TestCSVImportErrorIsLocalized(t *testing.T) {
	_, m := startInLocale(t, "de")
	if got, want := m.backupError(export.ErrNotBitwardenCSV), locales.In("de").NotBitwardenCSV(); got != want {
		t.Fatalf("CSV error = %q, want %q", got, want)
	}
}
