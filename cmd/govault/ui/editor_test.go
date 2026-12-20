package ui

import (
	"testing"
	"time"

	"github.com/txchen/govault/internal/vaultcore/state"
)

func TestEditorURIMatchWrapsInNarrowPane(t *testing.T) {
	app, m, root := startSecurityApp(t, newMockVaultService(state.StatusUnlocked), PlatformHooks{})
	app.Post(func() { m.StartCreateCipher(root) })
	app.WaitFor("id:editor-uri-0", 2*time.Second)
	uri := app.Find("id:editor-uri-0").Bounds()
	match := app.Find("id:editor-uri-match-0").Bounds()
	if match.Origin.Y != uri.Origin.Y || match.Origin.X < uri.Origin.X+uri.Size.Width {
		t.Fatalf("expected side-by-side fields: URI %v, match %v", uri, match)
	}

	app.Resize(MainWindowMinWidth, 900)
	uri = app.Find("id:editor-uri-0").Bounds()
	match = app.Find("id:editor-uri-match-0").Bounds()
	if match.Origin.Y < uri.Origin.Y+uri.Size.Height || uri.Size.Width < match.Size.Width {
		t.Fatalf("expected match below a full-width URI: URI %v, match %v", uri, match)
	}
}

func TestEditorSavesMatchModePerURI(t *testing.T) {
	svc := newMockVaultService(state.StatusUnlocked)
	app, m, root := startSecurityApp(t, svc, PlatformHooks{})
	checkSaved := func(wantFirst *int) {
		t.Helper()
		c, err := svc.GetCipher("c-new")
		if err != nil {
			t.Fatal(err)
		}
		uris := c.Login.URIs
		if len(uris) != 2 || uris[0].URI != "https://grafana.example.com" ||
			uriMatchFromWire(uris[0].Match) != uriMatchFromWire(wantFirst) ||
			uris[1].URI != "https://jellyfin.example.com" || uris[1].Match == nil || *uris[1].Match != 0 {
			t.Fatalf("saved URIs = %+v, want the selected match modes on their respective URIs", uris)
		}
	}

	app.Post(func() { m.StartCreateCipher(root) })
	app.WaitFor("id:editor-uri-0", 2*time.Second)
	app.Type("id:editor-name", "Homelab")
	app.Type("id:editor-uri-0", "https://grafana.example.com")
	app.Press("id:editor-uri-match-0")
	app.Press("id:editor-uri-match-0-2") // Host
	app.Press("id:editor-add-uri")
	app.Type("id:editor-uri-1", "https://jellyfin.example.com")
	app.Press("id:editor-uri-match-1")
	app.Press("id:editor-uri-match-1-1") // Base domain
	app.Press("id:editor-save")
	app.WaitUntil(2*time.Second, func() bool { return !m.EditMode.Get() && m.ActiveCipher.Get() != nil })
	checkSaved(new(1))

	app.Post(func() { m.StartEditCipher(root) })
	app.WaitFor("id:editor-uri-match-0 >> text:Host", 2*time.Second)
	app.Find("id:editor-uri-match-1 >> text:Base domain")
	app.Press("id:editor-uri-match-0")
	app.Press("id:editor-uri-match-0-0") // Default
	app.Press("id:editor-save")
	app.WaitUntil(2*time.Second, func() bool { return !m.EditMode.Get() })
	checkSaved(nil)
}
