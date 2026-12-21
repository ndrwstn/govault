package state

import (
	"errors"
	"slices"
	"testing"

	"github.com/txchen/govault/internal/fakeserver"
	"github.com/txchen/govault/internal/vaultcore/api"
)

func TestCollectionAccess(t *testing.T) {
	s, srv := teamVault(t, func(srv *fakeserver.Server) {
		srv.Configure(func(c *fakeserver.Config) { c.SecReadOnly = true })
	})
	ctx := t.Context()
	org := team
	s.collections["foreign"] = Collection{ID: "foreign", OrganizationID: "other"}
	for _, tc := range []struct {
		ids  []string
		want error
	}{
		{nil, ErrLastCollection},
		{[]string{eng, sec}, ErrReadOnlyCollection},
		{[]string{"foreign"}, ErrCollectionNotFound},
		{[]string{"unknown"}, ErrCollectionNotFound},
	} {
		if _, err := s.SetCipherCollections(ctx, shared, tc.ids); !errors.Is(err, tc.want) {
			t.Errorf("assign %v: %v", tc.ids, err)
		}
		if _, err := s.ShareCipher(ctx, fakeserver.ItemNote, team, tc.ids); !errors.Is(err, tc.want) {
			t.Errorf("share %v: %v", tc.ids, err)
		}
		if _, err := s.SaveCipher(ctx, &Cipher{Type: 1, Login: &Login{}, OrganizationID: &org, CollectionIDs: tc.ids}); !errors.Is(err, tc.want) {
			t.Errorf("create %v: %v", tc.ids, err)
		}
	}
	if _, err := s.ShareCipher(ctx, shared, "other", []string{eng}); !errors.Is(err, ErrOwnerChange) {
		t.Errorf("cross-org share: %v", err)
	}
	if _, err := s.ShareCipher(ctx, fakeserver.ItemTrashed, team, []string{eng}); !errors.Is(err, ErrCipherInTrash) {
		t.Errorf("trash: %v", err)
	}
	if _, err := s.SetCipherCollections(ctx, fakeserver.ItemOrgHidden, []string{eng}); !errors.Is(err, ErrHiddenByOrganization) {
		t.Errorf("hidden source: %v", err)
	}
	personal, _ := s.GetCipher(fakeserver.ItemNote)
	personal.OrganizationID = &org
	if _, err := s.SaveCipher(ctx, personal); !errors.Is(err, ErrOwnerChange) {
		t.Errorf("share via edit: %v", err)
	}
	check := func(want error) {
		t.Helper()
		if err := s.CheckCollectionSource(shared); !errors.Is(err, want) {
			t.Errorf("source: %v, want %v", err, want)
		}
		if _, err := s.SetCipherCollections(ctx, shared, []string{eng}); !errors.Is(err, want) {
			t.Errorf("assignment: %v, want %v", err, want)
		}
	}
	c := s.ciphers[shared]
	c.ReadOnly = true
	check(ErrReadOnlyCipher)
	c.ReadOnly = false
	c.HidePassword = true
	check(ErrHiddenByOrganization)
	c.HidePassword = false
	c.DeletedDate = c.RevisionDate
	check(ErrCipherInTrash)
	c.DeletedDate = nil
	login := c.Login
	c.Login = nil
	check(ErrInvalidCipherBody)
	c.Login = login
	key := s.orgKeys[team]
	delete(s.orgKeys, team)
	check(ErrOrganizationKeyMissing)
	for _, ids := range [][]string{nil, {eng}} {
		if _, err := s.ShareCipher(ctx, fakeserver.ItemNote, team, ids); !errors.Is(err, ErrOrganizationKeyMissing) {
			t.Errorf("missing target key with collections %v: %v", ids, err)
		}
	}
	s.orgKeys[team] = key
	s.localOnly = true
	check(ErrSignInRequired)
	s.localOnly = false
	if cipherWrites(srv) != 0 {
		t.Fatal("rejected change reached server")
	}
	srv.Close()
	if err := s.SyncNow(ctx); !errors.Is(err, api.ErrNetworkOffline) {
		t.Fatal(err)
	}
	check(api.ErrNetworkOffline)
	s.Lock()
	check(ErrLocked)
}

func TestCollectionAssignmentAndUnavailable(t *testing.T) {
	s, srv := teamVault(t, nil)
	ctx := t.Context()
	if col, err := s.CollectionDestination(team, sec); err != nil || !col.HidePasswords {
		t.Fatal("missing hidden destination warning")
	}
	for _, ids := range [][]string{{eng, sec}, {eng}, {eng, sec}} {
		c, err := s.SetCipherCollections(ctx, shared, ids)
		if err != nil || !slices.Equal(c.CollectionIDs, ids) {
			t.Fatalf("assign %v: %v", ids, err)
		}
	}
	reopenTeamVault(t, s)
	if c, err := s.GetCipher(shared); err != nil || !slices.Equal(c.CollectionIDs, []string{eng, sec}) {
		t.Fatal("assignment not persisted")
	}
	srv.Configure(func(c *fakeserver.Config) { c.CollectionsUnavailable = true })
	if c, err := s.SetCipherCollections(ctx, shared, []string{sec}); err != nil || c != nil {
		t.Fatalf("unavailable: %v, %v", c, err)
	}
	if _, err := s.GetCipher(shared); !errors.Is(err, ErrCipherNotFound) {
		t.Fatal("phantom item in memory")
	}
	reopenTeamVault(t, s)
	if _, err := s.GetCipher(shared); !errors.Is(err, ErrCipherNotFound) {
		t.Fatal("phantom item on disk")
	}
	if srv.Count(func(r fakeserver.Request) bool {
		return r.Method == "PUT" && r.Path == "/api/ciphers/"+shared+"/collections_v2"
	}) != 4 {
		t.Fatal("wrong assignment route")
	}
}

func TestCollectionPartialVisibility(t *testing.T) {
	s, _ := teamVault(t, func(srv *fakeserver.Server) {
		srv.Configure(func(c *fakeserver.Config) { c.SecReadOnly = true })
		srv.Mutate(shared, func(it map[string]any, _, _ func(string) any) { it["collectionIds"] = []string{eng, sec, "unknown"} })
	})
	for _, ids := range [][]string{{eng}, {eng, sec, "unknown"}} {
		c, err := s.SetCipherCollections(t.Context(), shared, ids)
		if err != nil || !slices.Equal(c.CollectionIDs, []string{eng, sec, "unknown"}) {
			t.Fatalf("lost unmodifiable links: %v", err)
		}
	}
	if _, err := s.SetCipherCollections(t.Context(), shared, []string{sec, "unknown"}); !errors.Is(err, ErrLastCollection) {
		t.Fatalf("removed last writable link: %v", err)
	}
}

func TestCollectionConcurrentChange(t *testing.T) {
	s, srv := teamVault(t, nil)
	ctx := t.Context()
	srv.SetCollections(shared, []string{eng, sec})
	if _, err := s.SetCipherCollections(ctx, shared, []string{eng}); !errors.Is(err, ErrCipherChanged) || cipherWrites(srv) != 0 {
		t.Fatalf("stale links overwritten: %v", err)
	}
	srv.SetCollections(shared, []string{eng})
	srv.Configure(func(c *fakeserver.Config) {
		c.OnWrite = func() {
			if _, err := s.SetCipherCollections(ctx, shared, []string{eng}); !errors.Is(err, ErrCipherChanged) {
				t.Errorf("overlapping assignment: %v", err)
			}
			if err := s.forceSync(ctx); err != nil {
				t.Error(err)
			}
		}
	})
	seq := s.snapSeq
	got, err := s.SetCipherCollections(ctx, shared, []string{sec})
	if err != nil || !slices.Equal(got.CollectionIDs, []string{sec}) || s.snapSeq != seq+2 {
		t.Fatalf("overlapping sync: %v", err)
	}
	if _, err := s.SetCipherCollections(ctx, shared, []string{eng}); !errors.Is(err, ErrHiddenByOrganization) {
		t.Fatalf("escalation: %v", err)
	}
}

func TestCollectionWriteCannotPublishAcrossLock(t *testing.T) {
	s, srv := teamVault(t, nil)
	srv.Configure(func(c *fakeserver.Config) {
		c.OnWrite = s.Lock
	})
	if _, err := s.ShareCipher(t.Context(), fakeserver.ItemNote, team, []string{eng}); err == nil {
		t.Fatal("share succeeded in a closed session")
	}
	reopenTeamVault(t, s)
	if c, err := s.GetCipher(fakeserver.ItemNote); err != nil || c.OrganizationID != nil {
		t.Fatal("response published after lock")
	}
}
