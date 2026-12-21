package ui

import (
	"maps"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/txchen/govault/cmd/govault/locales"
	"github.com/txchen/govault/internal/vaultcore/state"
)

type folderDrag struct {
	first    state.CipherSummary
	origin   core.Point
	ids      []string
	position *core.Signal[core.Point]
}

type dropTarget struct {
	folderID   string
	collection state.Collection
}

type folderDropState struct {
	ref *core.Ref
	dropTarget
}

func (m *AppModel) canChangeItems() bool {
	return m.LockState.Get() == state.StatusUnlocked && m.Route.Get() == RouteVault && !m.EditMode.Get() && m.writesAllowed()
}

func (m *AppModel) draggingItems() bool {
	d := m.itemDrag.Get()
	return d != nil && len(d.ids) > 0
}

func (m *AppModel) cancelItemDrag() {
	m.itemDrag.Set(nil)
	m.folderDrop.Set(folderDropState{})
}

// Observe rather than claim the touch so the list keeps vertical swipes.
func (m *AppModel) itemTouch(e core.TouchEvent, itemAt func() (state.CipherSummary, bool)) {
	if len(e.Touches) != 1 || e.Phase == core.TouchCancel || !m.canChangeItems() {
		m.cancelItemDrag()
		return
	}
	touch := e.Touches[0]
	switch e.Phase {
	case core.TouchStart:
		m.cancelItemDrag()
		if it, ok := itemAt(); ok && !it.Deleted {
			m.itemDrag.Set(&folderDrag{first: it, origin: touch.PagePosition})
		}
	case core.TouchMove:
		m.moveItemDrag(touch)
	case core.TouchEnd:
		m.dropItems(touch.PagePosition)
		m.cancelItemDrag()
	}
}

func (m *AppModel) moveItemDrag(touch core.Touch) {
	d := m.itemDrag.Get()
	if d == nil {
		return
	}
	at := touch.PagePosition
	if len(d.ids) == 0 {
		dx, dy := at.X-d.origin.X, at.Y-d.origin.Y
		if dx*dx+dy*dy < 4*4 {
			return
		}
		// NSGo's desktop mouse is touch zero; fingers start at one.
		if touch.ID != 0 && dy*dy >= dx*dx {
			m.cancelItemDrag()
			return
		}
		ids := []string{d.first.ID}
		if m.ListSelection.Has(d.first.ID) {
			ids = m.SelectedIDs()
		}
		d = &folderDrag{first: d.first, ids: ids, position: core.NewSignal(m.Scope, at)}
		m.itemDrag.Set(d)
	} else {
		d.position.Set(at)
	}
	m.folderDrop.Set(m.dropAt(at, d.ids))
}

func (m *AppModel) dropItems(at core.Point) {
	d, target := m.itemDrag.Get(), m.folderDrop.Get()
	if d == nil || target.ref == nil || !m.canChangeItems() {
		return
	}
	// A release may hit a different row without a preceding move.
	if _, hit := target.ref.HitTest(at); !hit {
		return
	}
	if target.collection.ID != "" {
		if items := m.collectionDropItems(d.ids, target.collection); len(items) > 0 {
			m.applyCollection(&collectionChange{col: target.collection, items: items})
		}
		return
	}
	if target.folderID != "" && !slices.ContainsFunc(m.Core.Folders(), func(f state.Folder) bool {
		return f.ID == target.folderID
	}) {
		return
	}
	var items []*state.Cipher
	for _, id := range d.ids {
		if c, err := m.Core.GetCipher(id); err == nil && c.DeletedDate == nil && !inFolder(c.FolderID, target.folderID) {
			items = append(items, c)
		}
	}
	if len(items) > 0 {
		m.moveSelection(items, target.folderID)
	}
}

func (m *AppModel) collectionDropItems(ids []string, col state.Collection) []*state.Cipher {
	if col.OrganizationID == "" || col.ReadOnly || col.HidePasswords {
		return nil
	}
	if current, err := m.Core.CollectionDestination(col.OrganizationID, col.ID); err != nil || current != col {
		return nil
	}
	var items []*state.Cipher
	for _, id := range ids {
		c, err := m.Core.GetCipher(id)
		if err != nil || ownerID(c) != col.OrganizationID || !m.canEditItem(c) || m.Core.CheckCollectionSource(id) != nil {
			return nil
		}
		if !slices.Contains(c.CollectionIDs, col.ID) {
			items = append(items, c)
		}
	}
	return items
}

func sidebarDropTarget(m *AppModel, target dropTarget, view core.View) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		ref := new(core.Ref)
		m.dropTargets[ref] = target
		cx.Cleanup(func() { delete(m.dropTargets, ref) })
		view.Ref = ref
		return view
	})
}

func (m *AppModel) dropAt(at core.Point, ids []string) folderDropState {
	for _, hit := range core.HitTest(at, slices.Collect(maps.Keys(m.dropTargets))...) {
		target := m.dropTargets[hit.Ref]
		if target.collection.ID != "" {
			if len(m.collectionDropItems(ids, target.collection)) > 0 {
				return folderDropState{ref: hit.Ref, dropTarget: target}
			}
			continue
		}
		for _, id := range ids {
			if it, ok := m.FilteredItems.Get(id); ok && !it.Deleted && !inFolder(it.FolderID, target.folderID) {
				return folderDropState{ref: hit.Ref, dropTarget: target}
			}
		}
	}
	return folderDropState{}
}

func (m *AppModel) folderDropHighlighted(folderID string) bool {
	return m.dropHighlighted(dropTarget{folderID: folderID})
}

func (m *AppModel) dropHighlighted(target dropTarget) bool {
	d := m.folderDrop.Get()
	return d.ref != nil && d.dropTarget == target
}

func (m *AppModel) dropStyle(target dropTarget) core.Style {
	if m.dropHighlighted(target) {
		return core.Style{Shadows: []core.BoxShadow{core.Ring(2, m.Scope.Palette().Selection)}}
	}
	return core.Style{}
}

func (m *AppModel) dragOverlay(_ *core.Scope) core.Node {
	d := m.itemDrag.Get()
	if d == nil || len(d.ids) == 0 {
		return nil
	}
	return core.Overlay{
		Topmost: true, PointerEvents: core.PointerEventsNone, OnCancel: m.cancelItemDrag,
		StyleFunc: func() core.Style {
			at := d.position.Get()
			return core.Style{Position: core.Absolute, Left: core.Pt(at.X + 8), Top: core.Pt(at.Y + 8)}
		},
		Children: []core.Node{m.dragPreview(d)},
	}
}

func (m *AppModel) dragPreview(d *folderDrag) core.Node {
	label := d.first.Name
	if len(d.ids) > 1 {
		label = locales.ItemsSelected(m.Scope, len(d.ids))
	}
	return core.View{
		TestID:                      "vault-drag-preview",
		AccessibilityElementsHidden: func() bool { return true },
		Class:                       "flex-row items-center gap-2 pl-1.5 pr-3 py-1.5 rounded-[10px] bg-gv-card border border-gv-line",
		Style: core.Style{Shadows: []core.BoxShadow{
			ui.Shadow(0, 8, 20, 0, core.RGBA(0x000000, 0.20)),
			core.Ring(0.5, core.RGBA(0x000000, 0.10)),
		}},
		Children: []core.Node{
			siteEmblem(m, d.first.URIs, d.first.Name, d.first.Type, d.first.Subtitle, 22),
			core.Text{MaxLines: 1, Class: "text-[12.5px] font-medium text-gv-fg", Content: label},
		},
	}
}
