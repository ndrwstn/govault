package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCollectionUpdateRequiresExplicitUnavailable(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`{"object":"optionalCipherDetails","unavailable":true,"cipher":null}`, true},
		{`{}`, false},
		{`{"unavailable":false,"cipher":null}`, false},
		{`{"unavailable":true,"cipher":{"id":"id"}}`, false},
		{`{"cipher":{"id":"other","collectionIds":["col"]}}`, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil || r.Method != "PUT" || r.URL.Path != "/api/ciphers/id/collections_v2" || string(body) != `{"collectionIds":["col"]}` {
				t.Errorf("unexpected assignment: %s %s %s", r.Method, r.URL.Path, body)
			}
			_, _ = io.WriteString(w, tc.body)
		}))
		c, err := NewClient(ClientConfig{ServerURL: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.UpdateCipherCollections(t.Context(), "token", "id", []string{"col"})
		srv.Close()
		if got != nil || (err == nil) != tc.valid {
			t.Errorf("%s: %v, %v", tc.body, got, err)
		}
	}
}

func TestOrganizationNilCollections(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || string(body["collectionIds"]) != "[]" {
			t.Errorf("%s: expected an empty collectionIds array, got %s (%v)", r.URL.Path, body["collectionIds"], err)
		}
		_, _ = io.WriteString(w, `{"id":"id"}`)
	}))
	defer srv.Close()
	c, err := NewClient(ClientConfig{ServerURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateOrganizationCipher(t.Context(), "token", &CipherPayload{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ShareCipher(t.Context(), "token", "id", &CipherPayload{}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestOrganizationWire(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			CollectionIDs []string                   `json:"collectionIds"`
			Cipher        map[string]json.RawMessage `json:"cipher"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		p := req.Cipher
		if len(req.CollectionIDs) != 1 || req.CollectionIDs[0] != "col" || p["collectionIds"] != nil || string(p["organizationId"]) != `"org"` || string(p["key"]) != `"wrapped"` || string(p["encryptedFor"]) != `"user"` {
			t.Error("invalid organization write envelope")
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /api/ciphers/create":
		case "PUT /api/ciphers/id/share":
			if string(p["attachments"]) != `{"att":"filename"}` || string(p["attachments2"]) != `{"att":{"fileName":"filename","key":"attachment-key"}}` {
				t.Error("invalid attachment metadata")
			}
		default:
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"object":"cipher","id":"id","organizationId":"org"}`)
	}))
	defer srv.Close()
	c, err := NewClient(ClientConfig{ServerURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	org, key, user := "org", "wrapped", "user"
	payload := &CipherPayload{OrganizationID: &org, Key: &key, EncryptedFor: &user}
	created, err := c.CreateOrganizationCipher(t.Context(), "token", payload, []string{"col"})
	if err != nil || created.ID != "id" {
		t.Fatalf("create: %v", err)
	}
	payload.Attachments = map[string]string{"att": "filename"}
	payload.Attachments2 = map[string]AttachmentPayload{"att": {FileName: "filename", Key: "attachment-key"}}
	shared, err := c.ShareCipher(t.Context(), "token", "id", payload, []string{"col"})
	if err != nil || shared.ID != "id" {
		t.Fatalf("share: %v", err)
	}
}
