package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/txchen/govault/internal/vaultcore/state"
)

// dragSetup adds a Personal folder beside the mock's Work and places the
// given items: placements maps a cipher ID to its folder ID.
func dragSetup(t *testing.T, app *nsgotest.App, m *AppModel, svc *mockVaultService, placements map[string]string) {
	t.Helper()
	svc.mu.Lock()
	svc.folders = append(svc.folders, state.Folder{ID: "f-personal", Name: "Personal"})
	for id, folderID := range placements {
		f := folderID
		svc.ciphers[id].FolderID = &f
	}
	svc.mu.Unlock()
	app.Post(m.RefreshVaultData)
	app.WaitFor("id:sidebar-folder >> text:Personal", 2*time.Second)
}

func cipherFolder(svc *mockVaultService, id string) string {
	svc.mu.RLock()
	defer svc.mu.RUnlock()
	c := svc.ciphers[id]
	if c == nil || c.FolderID == nil {
		return ""
	}
	return *c.FolderID
}

func folderRowSel(name string) string { return "id:sidebar-folder >> text:" + name }

// Dragging a selected row to a folder moves the whole selection, here
// leaving the item already there in place.
func TestDragSelectionToFolder(t *testing.T) {
	app, m, svc := selectionApp(t)
	dragSetup(t, app, m, svc, map[string]string{"c-charlie": "f-work"})

	app.Press(row("Alpha"))
	app.PressWith(row("Charlie"), core.Modifiers{Platform: true})
	app.DragTo(row("Charlie"), folderRowSel("Work"))

	app.WaitUntil(2*time.Second, func() bool { return cipherFolder(svc, "c-alpha") == "f-work" })
	if got := cipherFolder(svc, "c-charlie"); got != "f-work" {
		t.Fatalf("Charlie folder = %q, want f-work", got)
	}
	app.WaitUntil(2*time.Second, func() bool { return m.ListSelection.Len() == 0 })
	app.WaitFor("text:1 item moved", 2*time.Second)
}

// Dragging a row outside the selection moves that row alone, and No Folder
// is a drop target like any folder.
func TestDragUnselectedItemToNoFolder(t *testing.T) {
	app, m, svc := selectionApp(t)
	dragSetup(t, app, m, svc, map[string]string{"c-alpha": "f-personal", "c-charlie": "f-work"})

	app.Press(row("Alpha"))
	app.PressWith(row("Bravo"), core.Modifiers{Platform: true})
	app.DragTo(row("Charlie"), "id:sidebar-no-folder")

	app.WaitUntil(2*time.Second, func() bool { return !m.BulkBusy.Get() })
	svc.mu.RLock()
	unfiled := svc.ciphers["c-charlie"].FolderID == nil
	svc.mu.RUnlock()
	if !unfiled {
		t.Fatal("Charlie still has a folder")
	}
	if got := cipherFolder(svc, "c-alpha"); got != "f-personal" {
		t.Fatalf("Alpha folder = %q, want f-personal untouched", got)
	}
	app.WaitUntil(2*time.Second, func() bool { return m.ListSelection.Len() == 0 })
}

func dragPoint(src, dst *nsgotest.View) core.Point {
	pageOrigin := func(v *nsgotest.View) (core.Points, core.Points) {
		x, y := v.Frame.Origin.X, v.Frame.Origin.Y
		for p := v.Parent; p != nil; p = p.Parent {
			x += p.Frame.Origin.X - p.Offset.X
			y += p.Frame.Origin.Y - p.Offset.Y
		}
		return x, y
	}
	sx, sy := pageOrigin(src)
	dx, dy := pageOrigin(dst)
	return core.Point{X: dx + dst.Frame.Size.Width/2 - sx, Y: dy + dst.Frame.Size.Height/2 - sy}
}

func holdOverWork(t *testing.T, app *nsgotest.App, m *AppModel) *nsgotest.Finger {
	t.Helper()
	src := app.Find(row("Alpha"))
	start := dragPoint(src, src)
	finger := app.Touch(row("Alpha"), start)
	finger.Move(core.Point{X: start.X - 12, Y: start.Y})
	finger.Move(dragPoint(src, app.Find(folderRowSel("Work"))))
	if !app.Exists("id:vault-drag-preview") {
		t.Fatal("drag shows no preview")
	}
	if !m.folderDropHighlighted("f-work") {
		t.Fatalf("drop highlight = %+v, want Work active", m.folderDrop.Get())
	}
	return finger
}

func assertDragCleared(t *testing.T, app *nsgotest.App, m *AppModel) {
	t.Helper()
	if m.itemDrag.Get() != nil || m.folderDrop.Get().ref != nil || app.Exists("id:vault-drag-preview") {
		t.Fatal("drag, highlight or preview survived cancellation")
	}
}

func assertNoMove(t *testing.T, app *nsgotest.App, m *AppModel, svc *mockVaultService) {
	t.Helper()
	app.WaitUntil(2*time.Second, func() bool { return !m.BulkBusy.Get() })
	svc.mu.RLock()
	defer svc.mu.RUnlock()
	if svc.moveCalls != 0 {
		t.Fatalf("MoveCiphers called %d times, want none", svc.moveCalls)
	}
}

func TestDragInterrupted(t *testing.T) {
	for _, reason := range []string{"escape", "removed source", "removed target", "sidebar scroll", "blur", "edit", "lock", "offline", "cancel"} {
		t.Run(reason, func(t *testing.T) {
			app, m, svc := selectionApp(t)
			if reason == "sidebar scroll" {
				svc.mu.Lock()
				for i := range 40 {
					svc.folders = append(svc.folders, state.Folder{ID: fmt.Sprint(i), Name: fmt.Sprintf("Parent/%d", i)})
				}
				svc.mu.Unlock()
			}
			dragSetup(t, app, m, svc, nil)
			app.Press(row("Alpha"))
			if reason == "escape" || reason == "removed source" {
				app.PressWith(row("Bravo"), core.Modifiers{Platform: true})
			}
			if reason == "blur" {
				// Headless Touch and MouseDown report separate input streams.
				app.MouseDown(row("Alpha"), core.MouseButtonLeft)
			}
			finger := holdOverWork(t, app, m)
			switch reason {
			case "escape":
				app.Key("escape")
				if len(selected(m)) != 2 {
					t.Fatal("Escape cleared the selection")
				}
			case "removed source":
				now := time.Now()
				svc.mu.Lock()
				svc.ciphers["c-alpha"].DeletedDate = &now
				svc.mu.Unlock()
				app.Post(m.RefreshVaultData)
				app.Settle()
				assertDragCleared(t, app, m)
				app.Key("escape")
			case "removed target":
				svc.mu.Lock()
				svc.folders = svc.folders[1:]
				svc.mu.Unlock()
				app.Post(m.RefreshVaultData)
			case "sidebar scroll":
				app.Scroll("id:vault-sidebar", 29)
			case "blur":
				app.BlurWindow()
			case "edit":
				app.Key("mod+e")
				if !m.EditMode.Get() {
					t.Fatal("editor did not open")
				}
			case "lock":
				app.Key("mod+l")
				if m.LockState.Get() != state.StatusLocked {
					t.Fatal("vault did not lock")
				}
			case "offline":
				app.Post(func() { m.SyncState.Set(SyncOffline) })
			case "cancel":
				finger.Cancel()
			}
			app.Settle()
			assertDragCleared(t, app, m)
			if reason != "cancel" {
				finger.Lift()
			}
			assertNoMove(t, app, m, svc)
		})
	}
}

func TestDragVerticalSwipeScrollsList(t *testing.T) {
	for _, offline := range []bool{false, true} {
		t.Run(fmt.Sprintf("offline=%t", offline), func(t *testing.T) {
			app, m, svc := selectionApp(t)
			svc.mu.Lock()
			for i := range 50 {
				id := fmt.Sprintf("ZZ%03d", i)
				svc.ciphers[id] = &state.Cipher{ID: id, Name: id}
				svc.order = append(svc.order, id)
			}
			svc.mu.Unlock()
			app.Post(func() {
				m.RefreshVaultData()
				if offline {
					m.SyncState.Set(SyncOffline)
				}
			})
			app.WaitFor(row("ZZ003"), 2*time.Second)
			f := app.Touch(row("ZZ003"), core.Point{X: 20, Y: 8})
			for _, y := range []core.Points{4, 0, -10, -50, -100} {
				f.Move(core.Point{X: 20, Y: y})
				assertDragCleared(t, app, m)
			}
			f.Lift()
			if m.itemListOffset.Y <= 0 {
				t.Fatal("vertical swipe did not scroll the item list")
			}
		})
	}
}

func TestDragReleaseOutsideHighlight(t *testing.T) {
	app, m, svc := selectionApp(t)
	dragSetup(t, app, m, svc, nil)
	finger := holdOverWork(t, app, m)
	finger.LiftAt(dragPoint(app.Find(row("Alpha")), app.Find(folderRowSel("Personal"))))
	assertDragCleared(t, app, m)
	assertNoMove(t, app, m, svc)
}

// A movement below the drag threshold is an ordinary press, and dropping
// on the folder the items are already in moves nothing.
func TestDragShortPressAndAlreadyInFolder(t *testing.T) {
	app, m, svc := selectionApp(t)
	dragSetup(t, app, m, svc, map[string]string{"c-alpha": "f-work"})

	app.Drag(row("Alpha"), core.Point{X: 2})
	app.WaitUntil(2*time.Second, func() bool { return m.SelectedID.Get() == "c-alpha" })

	app.DragTo(row("Alpha"), folderRowSel("Work"))
	assertNoMove(t, app, m, svc)
	if got := selected(m); len(got) != 1 || got[0] != "c-alpha" {
		t.Fatalf("selection after a no-op drop = %v, want Alpha kept", got)
	}
	if got := cipherFolder(svc, "c-alpha"); got != "f-work" {
		t.Fatalf("Alpha folder = %q", got)
	}
}

// In Trash a drag moves nothing, as folder placement does not apply there.
func TestDragFromTrashDoesNotMove(t *testing.T) {
	app, m, svc := selectionApp(t)
	dragSetup(t, app, m, svc, nil)

	now := time.Now()
	svc.mu.Lock()
	svc.ciphers["c-alpha"].DeletedDate = &now
	svc.mu.Unlock()
	app.Post(func() {
		m.RefreshVaultData()
		m.SetSidebarFilter(state.SearchFilter{Category: state.FilterTrash})
	})
	app.WaitFor(row("Alpha"), 2*time.Second)

	app.DragTo(row("Alpha"), folderRowSel("Work"))
	assertNoMove(t, app, m, svc)
}

// Offline the selection can be inspected, not dragged onto a folder.
func TestDragOfflineDoesNotMove(t *testing.T) {
	app, m, svc := selectionApp(t)
	dragSetup(t, app, m, svc, nil)
	app.Post(func() { m.SyncState.Set(SyncOffline) })

	app.DragTo(row("Alpha"), folderRowSel("Work"))
	assertNoMove(t, app, m, svc)
}
