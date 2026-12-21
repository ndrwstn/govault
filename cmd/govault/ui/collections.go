package ui

import (
	"context"
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/txchen/govault/cmd/govault/locales"
	"github.com/txchen/govault/internal/vaultcore/state"
)

type DesktopVault interface {
	state.VaultService
	CollectionDestination(orgID, id string) (state.Collection, error)
	CheckCollectionSource(id string) error
	SetCipherCollections(context.Context, string, []string) (*state.Cipher, error)
	ShareCipher(context.Context, string, string, []string) (*state.Cipher, error)
}

func ownerID(c *state.Cipher) string {
	if c.OrganizationID == nil {
		return ""
	}
	return *c.OrganizationID
}

func (m *AppModel) writableLinks(org string, ids []string) []string {
	var links []string
	for _, col := range m.Collections.Get() {
		if col.OrganizationID == org && !col.ReadOnly && slices.Contains(ids, col.ID) {
			links = append(links, col.ID)
		}
	}
	return links
}

func (m *AppModel) collectionSubmenu(cx *core.Scope, menu []desktop.MenuItem, items []*state.Cipher) []desktop.MenuItem {
	if len(m.Organizations.Get()) == 0 {
		return menu
	}
	choices := m.collectionMenu(cx, items)
	return append(menu, desktop.MenuItem{Label: locales.AssignCollection(cx), Items: choices, Disabled: len(choices) == 0 || !m.writesAllowed()})
}

func (m *AppModel) canAssign(c *state.Cipher, col state.Collection) bool {
	org := ownerID(c)
	return col.OrganizationID != "" && !col.ReadOnly && (org == "" || org == col.OrganizationID) && m.canEditItem(c)
}

func (m *AppModel) collectionMenu(cx *core.Scope, items []*state.Cipher) []desktop.MenuItem {
	var menu []desktop.MenuItem
	gen, rev := m.LockGeneration(), m.vaultRev.Get()
	for _, col := range m.Collections.Get() {
		label := col.Name
		if len(m.Organizations.Get()) > 1 {
			label = locales.OrganizationCollections(cx, m.OrganizationName(&col.OrganizationID), label)
		}
		checked, enabled := false, false
		for _, c := range items {
			linked := slices.Contains(c.CollectionIDs, col.ID)
			if len(items) == 1 {
				checked = linked
			}
			if !m.canAssign(c, col) {
				continue
			}
			if !linked || len(items) == 1 && len(m.writableLinks(col.OrganizationID, c.CollectionIDs)) > 1 {
				enabled = true
				break
			}
		}
		entry := desktop.MenuItem{Label: label, Checkable: len(items) == 1, Checked: checked, Disabled: !enabled || !m.canChangeItems()}
		if !entry.Disabled {
			entry.OnSelect = func() {
				if m.StillUnlocked(gen) && rev == m.vaultRev.Get() && m.canChangeItems() {
					m.assignCollection(items, col, checked)
				}
			}
		}
		menu = append(menu, entry)
	}
	return menu
}

type collectionChange struct {
	col       state.Collection
	orgName   string
	items     []*state.Cipher
	selection []string
	gen       uint64
	account   string
	personal  int
	remove    bool
}

func (m *AppModel) assignCollection(items []*state.Cipher, col state.Collection, remove bool) {
	change := &collectionChange{
		col: col, orgName: m.OrganizationName(&col.OrganizationID), remove: remove,
		gen: m.LockGeneration(), account: m.Prefs.Get().AccountID,
	}
	if change.orgName == "" {
		m.ShowToast(ui.ToastError, locales.AssignCollection(m.Scope), locales.ErrorCollectionMissing(m.Scope))
		return
	}
	var sourceErr error
	var hasPersonal bool
	for _, c := range items {
		change.selection = append(change.selection, c.ID)
		hasPersonal = hasPersonal || ownerID(c) == ""
		if !m.canAssign(c, col) || slices.Contains(c.CollectionIDs, col.ID) != remove {
			continue
		}
		if err := m.Core.CheckCollectionSource(c.ID); err != nil {
			sourceErr = err
			continue
		}
		if ownerID(c) == "" {
			change.personal++
		}
		change.items = append(change.items, c)
	}
	if len(change.items) == 0 {
		if sourceErr != nil {
			m.ShowToast(ui.ToastError, locales.AssignCollection(m.Scope), m.errorText(sourceErr))
		}
		return
	}
	if !change.current(m) {
		return
	}
	if hasPersonal {
		m.shareDialog.Set(change)
		return
	}
	m.applyCollection(change)
}

func (d *collectionChange) current(m *AppModel) bool {
	if !m.StillUnlocked(d.gen) || d.account != m.Prefs.Get().AccountID || !m.canChangeItems() {
		return false
	}
	ids := d.selection
	if len(ids) == 1 {
		return m.SelectedID.Get() == ids[0]
	}
	return m.MultiSelected() && slices.Equal(ids, m.SelectedIDs())
}

func (m *AppModel) confirmTransfer() {
	d := m.shareDialog.Get()
	m.shareDialog.Set(nil)
	if d == nil || !d.current(m) {
		return
	}
	run := func() {
		if d.current(m) {
			m.applyCollection(d)
		}
	}
	for _, c := range d.items {
		if ownerID(c) == "" && c.Reprompt == 1 {
			m.openRepromptDialog(RepromptTransfer, run)
			return
		}
	}
	run()
}

func sameCollectionSource(a, b *state.Cipher) bool {
	if a == nil || b == nil || a.ID != b.ID || a.Type != b.Type || a.Name != b.Name || a.Reprompt != b.Reprompt || ownerID(a) != ownerID(b) || !slices.Equal(a.CollectionIDs, b.CollectionIDs) {
		return false
	}
	return a.RevisionDate == b.RevisionDate || a.RevisionDate != nil && b.RevisionDate != nil && a.RevisionDate.Equal(*b.RevisionDate)
}

func (m *AppModel) applyCollection(d *collectionChange) {
	m.runBulk(d.items, bulkCollections, func(ctx context.Context, c *state.Cipher) error {
		col, err := m.Core.CollectionDestination(d.col.OrganizationID, d.col.ID)
		if err != nil {
			return err
		}
		cur, err := m.Core.GetCipher(c.ID)
		if err != nil {
			return err
		}
		if col != d.col || !sameCollectionSource(c, cur) || cur.DeletedDate != nil || cur.ReadOnly || cur.HidePassword {
			return state.ErrCipherChanged
		}
		if ownerID(c) == "" {
			if d.personal == 0 || d.remove {
				return state.ErrOwnerChange
			}
			_, err = m.Core.ShareCipher(ctx, c.ID, col.OrganizationID, []string{col.ID})
		} else {
			ids := slices.Clone(c.CollectionIDs)
			if d.remove {
				ids = slices.DeleteFunc(ids, func(id string) bool { return id == col.ID })
			} else {
				ids = append(ids, col.ID)
			}
			_, err = m.Core.SetCipherCollections(ctx, c.ID, ids)
		}
		return err
	})
}

func transferDialog(cx *core.Scope, m *AppModel) core.Node {
	cancel := func() { m.shareDialog.Set(nil) }
	return ui.Dialog{
		TestID: "share-dialog", Title: locales.MoveToOrg(cx),
		Open: func() bool { return m.shareDialog.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				cancel()
			}
		},
		OnConfirm: cancel,
		DescriptionFunc: func() string {
			d := m.shareDialog.Get()
			if d == nil {
				return ""
			}
			if len(d.selection) == 1 {
				return locales.TransferItem(cx, d.items[0].Name, d.orgName, d.col.Name)
			}
			return locales.TransferCounts(cx, d.orgName, d.col.Name, d.personal, len(d.items)-d.personal, len(d.selection)-len(d.items))
		},
		Children: []core.Node{
			core.Text{Class: "text-[13px] text-gv-fg", Content: locales.TransferDisclosure(cx)},
			core.Show{When: func() bool { d := m.shareDialog.Get(); return d != nil && d.col.HidePasswords }, Then: func(cx *core.Scope) core.Node {
				return core.Text{TestID: "share-warning", Class: "text-[13px] font-medium text-gv-warn", Content: locales.TransferHidden(cx)}
			}},
		},
		Footer: []core.Node{
			ui.Button{TestID: "share-cancel", Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, OnPress: cancel},
			ui.Button{TestID: "share-confirm", Text: locales.MoveToOrg(cx), Variant: ui.ButtonDanger, OnPress: m.confirmTransfer},
		},
	}
}
