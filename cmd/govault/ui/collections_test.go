package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/txchen/govault/internal/vaultcore/api"
	"github.com/txchen/govault/internal/vaultcore/state"
)

func (m *mockVaultService) CollectionDestination(org, id string) (state.Collection, error) {
	for _, col := range m.Collections() {
		if col.OrganizationID == org && col.ID == id {
			if col.ReadOnly {
				return col, state.ErrReadOnlyCollection
			}
			return col, nil
		}
	}
	return state.Collection{}, state.ErrCollectionNotFound
}

func (m *mockVaultService) CheckCollectionSource(id string) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sourceErr
}

func (m *mockVaultService) SetCipherCollections(ctx context.Context, id string, ids []string) (*state.Cipher, error) {
	return m.changeLinks(ctx, id, "", ids)
}

func (m *mockVaultService) ShareCipher(ctx context.Context, id, org string, ids []string) (*state.Cipher, error) {
	return m.changeLinks(ctx, id, org, ids)
}

func (m *mockVaultService) changeLinks(ctx context.Context, id, org string, ids []string) (*state.Cipher, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if org == "" {
		m.collectionWrites++
	} else {
		m.shareWrites++
	}
	if ctx.Value(mockSessionKey{}) != m.session {
		return nil, state.ErrLocked
	}
	if m.collectionErr != nil {
		return nil, m.collectionErr
	}
	if m.unavailable {
		delete(m.ciphers, id)
		m.order = slices.DeleteFunc(m.order, func(s string) bool { return s == id })
		return nil, nil
	}
	c := *m.ciphers[id]
	if org != "" {
		c.OrganizationID = &org
	}
	c.CollectionIDs = slices.Clone(ids)
	m.ciphers[id] = &c
	return &c, nil
}

func (m *mockVaultService) assertWrites(t *testing.T, links, shares int) {
	t.Helper()
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.collectionWrites != links || m.shareWrites != shares {
		t.Fatalf("got %d link writes, %d shares; want %d, %d", m.collectionWrites, m.shareWrites, links, shares)
	}
}

func teamVault() *mockVaultService {
	s := newMockVaultService(state.StatusUnlocked)
	s.organizations = []state.Organization{{ID: "a", Name: "Acme", Enabled: true}, {ID: "b", Name: "Beta", Enabled: true}}
	s.collections = []state.Collection{
		{ID: "dev", Name: "Dev", OrganizationID: "a"},
		{ID: "ops", Name: "Ops", OrganizationID: "a"},
		{ID: "ro", Name: "Audit", OrganizationID: "a", ReadOnly: true},
		{ID: "hidden", Name: "Support", OrganizationID: "a", HidePasswords: true},
		{ID: "other", Name: "Sales", OrganizationID: "b"},
	}
	c := s.ciphers["c-github"]
	c.OrganizationID, c.CollectionIDs = new("a"), []string{"dev", "ro", "unknown"}
	return s
}

const assign = "Assign to Collection"

func TestCollectionsButton(t *testing.T) {
	plain, _ := startVaultDesktopApp(t, newMockVaultService(state.StatusUnlocked))
	plain.Press(row("GitHub"))
	if plain.Exists("id:detail-collections") {
		t.Fatal("personal-only account has a collections button")
	}
	app, _ := startVaultDesktopApp(t, teamVault())
	app.Resize(900, 900)
	app.Press(row("GitHub"))
	app.Settle()
	const button = "id:detail-collections"
	btn := app.Find(button)
	b, title := btn.Bounds(), app.Find("id:detail-title").Bounds()
	if b.Origin.Y < title.Origin.Y+title.Size.Height || app.Find("id:detail-edit").Bounds().Origin.X >= 900 || !strings.Contains(btn.Props.Label, "Acme") {
		t.Fatalf("narrow header: %v title %v, label %q", b, title, btn.Props.Label)
	}
	app.Focus("id:detail-archive")
	app.Key("tab")
	app.Settle()
	if !app.Find(button).Focused {
		t.Fatal("Tab did not focus Collections")
	}
	for _, action := range []string{"enter", "space", "click"} {
		if action == "click" {
			app.Press(button)
		} else {
			app.Key(action)
		}
		app.Settle()
		want := core.Point{X: b.Origin.X, Y: b.Origin.Y + b.Size.Height}
		if len(app.PopupMenu) != 5 || app.PopupAt != want || want.X == 0 || want.Y == 0 {
			t.Fatalf("%s: popup at %v, want %v, menu %v", action, app.PopupAt, want, app.PopupMenu)
		}
		app.ClosePopup()
	}
}

func TestCollectionsMenu(t *testing.T) {
	s := teamVault()
	app, m := startVaultDesktopApp(t, s)
	app.RightClick(row("GitHub"))
	app.ChoosePopup(assign, "Acme · Ops")
	app.WaitUntil(time.Second, func() bool { return !m.BulkBusy.Get() })
	s.assertWrites(t, 1, 0)
	if got := m.ActiveCipher.Get(); got == nil || !slices.Equal(got.CollectionIDs, []string{"dev", "ro", "unknown", "ops"}) {
		t.Fatalf("after add: %+v", got)
	}
	app.Press("id:detail-collections")
	if !app.PopupMenu[1].Checked || app.PopupMenu[1].Disabled {
		t.Fatal(app.PopupMenu)
	}
	app.ChoosePopup("Acme · Ops")
	app.WaitUntil(time.Second, func() bool { return !m.BulkBusy.Get() })
	app.Press("id:detail-collections")
	choices := app.PopupMenu
	if !choices[0].Checked || !choices[0].Disabled || choices[1].Checked || !choices[2].Disabled || !choices[4].Disabled {
		t.Fatal(choices)
	}
	s.mu.Lock()
	s.unavailable = true
	s.mu.Unlock()
	app.ChoosePopup("Acme · Ops")
	app.WaitUntil(time.Second, func() bool { return !m.BulkBusy.Get() && m.ActiveCipher.Get() == nil && m.ListSelection.Len() == 0 })
	s.assertWrites(t, 3, 0)
}

func TestCollectionsRemovingCurrentFilterKeepsDetail(t *testing.T) {
	s := teamVault()
	s.ciphers["c-github"].CollectionIDs = []string{"dev", "ops"}
	app, m := startVaultDesktopApp(t, s)
	app.Press("id:sidebar-collection >> text:Dev")
	app.Press(row("GitHub"))
	app.Press("id:detail-collections")
	app.ChoosePopup("Acme · Dev")
	app.WaitUntil(time.Second, func() bool { return !m.BulkBusy.Get() })
	s.assertWrites(t, 1, 0)
	if c := m.ActiveCipher.Get(); c == nil || c.ID != "c-github" || slices.Contains(c.CollectionIDs, "dev") {
		t.Fatalf("detail after removing filter membership: %+v", c)
	}
}

func TestCollectionsTransfer(t *testing.T) {
	s := teamVault()
	app, m := startVaultDesktopApp(t, s)
	open := func() {
		app.RightClick(row("SSH Recovery Note"))
		app.ChoosePopup(assign, "Acme · Support")
		app.WaitFor("id:share-warning", time.Second)
		app.Find("text:Move “SSH Recovery Note” permanently to Acme → Support?")
	}
	open()
	app.Key("enter")
	app.Settle()
	if m.shareDialog.Get() != nil {
		t.Fatal("Return should cancel")
	}
	open()
	app.Press("id:share-cancel")
	app.Settle()
	s.assertWrites(t, 0, 0)
	open()
	app.Press("id:share-confirm")
	app.WaitUntil(time.Second, func() bool { return !m.BulkBusy.Get() })
	s.assertWrites(t, 0, 1)
	if c := m.ActiveCipher.Get(); c == nil || ownerID(c) != "a" || !m.PasswordHidden(c) {
		t.Fatalf("after share: %+v", c)
	}
	for _, item := range m.collectionMenu(m.Scope, []*state.Cipher{m.ActiveCipher.Get()}) {
		if !item.Disabled {
			t.Fatalf("hidden source enabled: %v", item)
		}
	}
}

func TestCollectionsBulkReprompt(t *testing.T) {
	s := teamVault()
	s.ciphers["c-note"].Reprompt = 1
	s.ciphers["ro"] = &state.Cipher{ID: "ro", Type: api.CipherTypeLogin, Login: &state.Login{}, Name: "Locked", ReadOnly: true}
	s.order = append(s.order, "ro")
	app, m, _ := startSecurityApp(t, s, PlatformHooks{})
	app.Press(row("GitHub"))
	app.PressWith(row("SSH Recovery Note"), core.Modifiers{Platform: true})
	app.PressWith(row("Locked"), core.Modifiers{Platform: true})
	open := func() {
		app.RightClick(row("GitHub"))
		app.ChoosePopup(assign, "Acme · Ops")
		app.WaitFor("id:share-confirm", time.Second)
		d := m.shareDialog.Get()
		if d == nil || d.personal != 1 || len(d.items) != 2 || len(d.selection) != 3 {
			t.Fatalf("wrong breakdown: %+v", d)
		}
		app.Press("id:share-confirm")
		app.WaitFor("id:reprompt-password", time.Second)
		s.assertWrites(t, 0, 0)
	}
	open()
	stale := m.Reprompt.Get().OnAllow
	app.Post(m.CloseReprompt)
	app.Settle()
	open()
	app.Post(stale)
	app.Settle()
	s.assertWrites(t, 0, 0)
	app.Type("id:reprompt-password", "master-password")
	app.Press("id:reprompt-confirm")
	app.WaitUntil(2*time.Second, func() bool { return !m.Reprompt.Get().Open && !m.BulkBusy.Get() })
	s.assertWrites(t, 1, 1)
	if c, _ := s.GetCipher("c-github"); !slices.Contains(c.CollectionIDs, "dev") || !slices.Contains(c.CollectionIDs, "ops") {
		t.Fatal("bulk assignment replaced links")
	}
}

func TestCollectionsRepromptSelectionChange(t *testing.T) {
	s := teamVault()
	s.ciphers["c-note"].Reprompt = 1
	app, m := startVaultDesktopApp(t, s)
	app.Press(row("SSH Recovery Note"))
	app.Press("id:detail-collections")
	app.ChoosePopup("Acme · Ops")
	app.Press("id:share-confirm")
	app.WaitFor("id:reprompt-password", time.Second)
	allow := m.Reprompt.Get().OnAllow
	app.Post(func() { m.SelectCipher(m.Scope, "c-github") })
	app.Settle()
	app.Post(allow)
	app.Settle()
	s.assertWrites(t, 0, 0)
}

func TestCollectionsStaleTransfer(t *testing.T) {
	for _, reason := range []string{"refresh", "protected", "access", "destination"} {
		t.Run(reason, func(t *testing.T) {
			s := teamVault()
			app, m := startVaultDesktopApp(t, s)
			app.Press(row("SSH Recovery Note"))
			app.Press("id:detail-collections")
			app.ChoosePopup("Acme · Dev")
			app.WaitFor("id:share-confirm", time.Second)
			if reason == "refresh" {
				app.Post(m.RefreshVaultData)
				app.Settle()
				if m.shareDialog.Get() != nil {
					t.Fatal("refresh left transfer pending")
				}
			} else {
				s.mu.Lock()
				switch reason {
				case "protected":
					s.ciphers["c-note"].Reprompt = 1
				case "access":
					s.ciphers["c-note"].HidePassword = true
				case "destination":
					s.collections[0].HidePasswords = true
				}
				s.mu.Unlock()
				app.Press("id:share-confirm")
				app.WaitUntil(time.Second, func() bool { return !m.BulkBusy.Get() })
			}
			s.assertWrites(t, 0, 0)
		})
	}
}

func TestCollectionsSourceErrors(t *testing.T) {
	for _, err := range []error{state.ErrShareRequiresItemKeyForAttachments, state.ErrShareAttachmentKeyMissing, state.ErrSealedField} {
		s := teamVault()
		s.sourceErr = fmt.Errorf("wrapped: %w", err)
		app, m := startVaultDesktopApp(t, s)
		app.Press(row("SSH Recovery Note"))
		app.Press("id:detail-collections")
		app.ChoosePopup("Acme · Dev")
		message := m.errorText(err)
		if strings.Contains(message, "state:") || message == "" {
			t.Fatal(message)
		}
		app.WaitFor("text:"+message, time.Second)
		s.assertWrites(t, 0, 0)
	}
}

func TestCollectionsCreateAllTypes(t *testing.T) {
	for typ := api.CipherTypeLogin; typ <= api.CipherTypePassport; typ++ {
		t.Run(fmt.Sprint(typ), func(t *testing.T) {
			s := teamVault()
			app, m := startVaultDesktopApp(t, s)
			app.Post(func() {
				m.StartCreateCipher(m.Scope)
				m.MutateDraft(func(d *EditDraft) { d.Type = typ; d.Name = "Team" })
			})
			app.WaitFor("id:editor-owner", time.Second)
			app.Press("id:editor-owner")
			app.Press("id:editor-owner-1")
			app.Press("id:editor-save")
			app.WaitFor("id:editor-error", time.Second)
			if !m.EditMode.Get() || app.Exists("id:editor-collection-ro") || app.Exists("id:editor-collection-other") {
				t.Fatal("invalid collection options")
			}
			app.Press("id:editor-collection-ops")
			app.Press("id:editor-save")
			app.WaitUntil(time.Second, func() bool { return !m.EditMode.Get() })
			c, err := s.GetCipher("c-new")
			if err != nil || c.Type != typ || !c.ValidRecordBody() || ownerID(c) != "a" || !slices.Equal(c.CollectionIDs, []string{"ops"}) {
				t.Fatalf("save: %+v, %v", c, err)
			}
		})
	}
}

func TestCollectionsPersonalEditor(t *testing.T) {
	s := teamVault()
	app, _ := startVaultDesktopApp(t, s)
	app.Press(row("SSH Recovery Note"))
	app.Press("id:detail-edit")
	app.Find("id:editor-owner-fixed")
	if app.Exists("id:editor-owner") || app.Exists("id:editor-collection-dev") {
		t.Fatal("existing personal item offers transfer in editor")
	}
	app.Press("id:editor-save")
	app.WaitFor("id:detail-title", time.Second)
	s.assertWrites(t, 0, 0)
}

func TestCollectionsAdminContentOnlyEdit(t *testing.T) {
	s := teamVault()
	s.collections = nil
	original := slices.Clone(s.ciphers["c-github"].CollectionIDs)
	app, m := startVaultDesktopApp(t, s)
	app.Press(row("GitHub"))
	if label := app.Find("id:detail-collections").Props.Label; label != "Collections · Acme" {
		t.Fatalf("unlisted memberships label = %q", label)
	}
	app.Press("id:detail-edit")
	app.Find("id:editor-owner-fixed")
	if app.Exists("id:editor-pane >> text:Collections") {
		t.Fatal("empty Collections row shown")
	}
	app.Post(func() { m.MutateDraft(func(d *EditDraft) { d.Name = "Renamed" }) })
	app.Settle()
	app.Press("id:editor-save")
	app.WaitUntil(time.Second, func() bool { return !m.EditMode.Get() })
	s.assertWrites(t, 0, 0)
	c, err := s.GetCipher("c-github")
	if err != nil || c.Name != "Renamed" || ownerID(c) != "a" || !slices.Equal(c.CollectionIDs, original) {
		t.Fatalf("content-only edit: %+v, %v", c, err)
	}
}

func TestCollectionsEdit(t *testing.T) {
	for _, fail := range []bool{false, true} {
		s := teamVault()
		if fail {
			s.collectionErr = state.ErrCipherChanged
		}
		app, m := startVaultDesktopApp(t, s)
		app.Press(row("GitHub"))
		app.Press("id:detail-edit")
		app.Find("id:editor-owner-fixed")
		if app.Exists("id:editor-owner") {
			t.Fatal("cannot change owner")
		}
		app.Press("id:editor-collection-dev")
		app.Press("id:editor-save")
		app.WaitFor("id:editor-error", time.Second)
		app.Press("id:editor-collection-ops")
		app.Post(func() { m.MutateDraft(func(d *EditDraft) { d.Name = "Changed" }) })
		app.Settle()
		app.Press("id:editor-save")
		app.WaitUntil(time.Second, func() bool { return !m.EditMode.Get() })
		s.assertWrites(t, 1, 0)
		if fail {
			app.WaitFor("text:Item saved, but collections were not updated", time.Second)
		}
		if c := m.ActiveCipher.Get(); c == nil || c.Name != "Changed" || slices.Contains(c.CollectionIDs, "ops") == fail {
			t.Fatalf("after edit, failure=%t: %+v", fail, c)
		}
	}
}

func TestCollectionsDrag(t *testing.T) {
	for _, tc := range []struct {
		name, dest string
		writes     int
	}{
		{"same", "Ops", 1}, {"multiple", "Ops", 2}, {"personal", "Ops", 0}, {"mixed", "Ops", 0}, {"hidden", "Ops", 0}, {"read-only", "Ops", 0}, {"other", "Sales", 0}, {"read-only target", "Audit", 0}, {"hidden target", "Support", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := teamVault()
			c := s.ciphers["c-github"]
			switch tc.name {
			case "multiple":
				s.ciphers["c-note"].OrganizationID = new("a")
				s.ciphers["c-note"].CollectionIDs = []string{"dev"}
			case "personal":
				c.OrganizationID, c.CollectionIDs = nil, nil
			case "hidden":
				c.HidePassword = true
			case "read-only":
				c.ReadOnly = true
			}
			app, m := startVaultDesktopApp(t, s)
			app.Resize(1100, 1100)
			app.Press(row("GitHub"))
			if tc.name == "multiple" || tc.name == "mixed" {
				app.PressWith(row("SSH Recovery Note"), core.Modifiers{Platform: true})
			}
			src := app.Find(row("GitHub"))
			start := dragPoint(src, src)
			finger := app.Touch(row("GitHub"), start)
			finger.Move(core.Point{X: start.X - 12, Y: start.Y})
			finger.Move(dragPoint(src, app.Find("id:sidebar-collection >> text:"+tc.dest)))
			if (m.folderDrop.Get().ref != nil) != (tc.writes > 0) {
				t.Fatalf("unexpected highlight: %+v", m.folderDrop.Get())
			}
			finger.Lift()
			app.WaitUntil(time.Second, func() bool { return !m.BulkBusy.Get() })
			s.assertWrites(t, tc.writes, 0)
			if m.shareDialog.Get() != nil {
				t.Fatal("drag opened a transfer")
			}
		})
	}
}
