package fakeserver

import (
	"maps"
	"net/http"
	"slices"
	"time"
)

// SetCollections changes links without advancing the cipher revision.
func (s *Server) SetCollections(id string, ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, it := s.findItem(id); it != nil {
		it["collectionIds"] = slices.Clone(ids)
		s.bump()
	}
}

func (s *Server) writableCollection(id string) bool {
	return id == CollectionEng || id == CollectionSec && !s.cfg.SecReadOnly
}

func (s *Server) postedCollections(w http.ResponseWriter, body obj) ([]string, bool) {
	if s.cfg.OrganizationWriteFails {
		errMessage(w, 500, "Organization write refused")
		return nil, false
	}
	posted, ok := body["collectionIds"].([]any)
	if !ok {
		errMessage(w, 422, "Missing collectionIds")
		return nil, false
	}
	ids := []string{}
	for _, v := range posted {
		id, _ := v.(string)
		if !s.writableCollection(id) {
			errMessage(w, 400, "No rights to modify the collection")
			return nil, false
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, true
}

func (s *Server) writeOrganization(w http.ResponseWriter, body obj, index int, prev obj) {
	p, _ := body["cipher"].(obj)
	if !checkUser(w, p) {
		return
	}
	ids, ok := s.postedCollections(w, body)
	if !ok {
		return
	}
	if p["organizationId"] != OrgID || len(ids) == 0 || prev["organizationId"] != nil || prev["edit"] == false {
		errMessage(w, 400, "Invalid organization or collections")
		return
	}
	var id string
	if prev == nil {
		id = s.newID()
	} else {
		id = prev["id"].(string)
		if last, ok := p["lastKnownRevisionDate"].(string); ok && newerBy(prev["revisionDate"], last) > time.Second {
			errMessage(w, 400, staleMessage)
			return
		}
	}
	it := toItem(p, id, prev)
	it["archivedDate"] = p["archivedDate"]
	it["collectionIds"] = ids
	it["viewPassword"] = slices.Contains(ids, CollectionEng) && !s.cfg.EngHidesPasswords
	if prev == nil {
		s.items = append(s.items, it)
	} else {
		for k := range prev {
			if _, known := it[k]; !known {
				it[k] = p[k]
			}
		}
		metadata, _ := p["attachments2"].(obj)
		attachments, _ := it["attachments"].([]obj)
		for _, a := range attachments {
			if m, ok := metadata[a["id"].(string)].(obj); ok {
				a["fileName"], a["key"] = m["fileName"], m["key"]
			}
		}
		s.items[index] = it
	}
	s.bump()
	if s.cfg.OmitWriteCollections {
		it = maps.Clone(it)
		delete(it, "collectionIds")
		it["object"] = "cipher"
	}
	writeJSON(w, 200, it)
}

func (s *Server) updateCollections(w http.ResponseWriter, body obj, index int, it obj, v2 bool) {
	if it["organizationId"] != OrgID || it["edit"] != true || it["viewPassword"] != true {
		errMessage(w, 400, "Collection cannot be changed")
		return
	}
	ids, ok := s.postedCollections(w, body)
	if !ok {
		return
	}
	current, _ := it["collectionIds"].([]string)
	for _, id := range current {
		if !s.writableCollection(id) {
			ids = append(ids, id)
		}
	}
	it["collectionIds"], it["revisionDate"] = ids, now()
	it["viewPassword"] = slices.Contains(ids, CollectionEng) && !s.cfg.EngHidesPasswords
	s.bump()
	if s.cfg.CollectionsUnavailable || len(ids) == 0 {
		s.items = slices.Delete(s.items, index, index+1)
		it = nil
	}
	if v2 {
		writeJSON(w, 200, obj{"object": "optionalCipherDetails", "unavailable": it == nil, "cipher": it})
	} else if it == nil {
		errMessage(w, 400, "Cipher is no longer accessible")
	} else {
		writeJSON(w, 200, it)
	}
}
