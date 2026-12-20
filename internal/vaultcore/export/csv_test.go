package export

import (
	"errors"
	"testing"

	"github.com/txchen/govault/internal/vaultcore/api"
)

const csvHeader = "folder,favorite,type,name,notes,fields,reprompt,archivedDate,login_uri,login_username,login_password,login_totp\r\n"

const sampleCSV = csvHeader +
	"Work,1,login,GitHub,Primary,\"Recovery: a7f2-9c1e\nPin: 1234\",0,,https://github.com,alice@gh.example.com,gh-secret,JBSWY3DPEHPK3PXP\r\n" +
	"Work,,note,Scratch,,,0,,,,,\r\n" +
	",,login,Bank Server,,PIN: 99,1,2026-01-02T03:04:05Z,https://bank.example.com,alice,,\r\n"

func TestReadCSV(t *testing.T) {
	v, err := ReadCSV([]byte(sampleCSV))
	if err != nil {
		t.Fatalf("ReadCSV: %v", err)
	}
	if len(v.Folders) != 1 || v.Folders[0].Name != "Work" {
		t.Fatalf("folders = %+v", v.Folders)
	}
	if len(v.Items) != 3 {
		t.Fatalf("items = %+v", v.Items)
	}
	it := v.Items[0]
	if it.Type != api.CipherTypeLogin || it.Name != "GitHub" || !it.Favorite || it.Notes == nil || *it.Notes != "Primary" {
		t.Fatalf("item 0 = %+v", it)
	}
	if it.Login == nil || it.Login.Username == nil || *it.Login.Username != "alice@gh.example.com" || it.Login.Password == nil || *it.Login.Password != "gh-secret" {
		t.Fatalf("login = %+v", it.Login)
	}
	if len(it.Login.URIs) != 1 || it.Login.URIs[0].URI == nil || *it.Login.URIs[0].URI != "https://github.com" {
		t.Fatalf("uris = %+v", it.Login.URIs)
	}
	if len(it.Fields) != 2 || it.Fields[0].Name == nil || *it.Fields[0].Name != "Recovery" || it.Fields[1].Value == nil || *it.Fields[1].Value != "1234" {
		t.Fatalf("fields = %+v", it.Fields)
	}
	if it.FolderID == nil || *it.FolderID != v.Folders[0].ID {
		t.Fatalf("folder = %v", it.FolderID)
	}
	if note := v.Items[1]; note.Type != api.CipherTypeSecureNote || note.SecureNote == nil {
		t.Fatalf("note = %+v", note)
	}
	third := v.Items[2]
	if third.Reprompt != 1 || third.ArchivedDate == nil || third.FolderID != nil {
		t.Fatalf("third = %+v", third)
	}
}

func TestReadCSVOrganization(t *testing.T) {
	data := "collections,type,name,notes,login_uri,login_username,login_password\n" +
		"Team, Note ,Shared note,Body,,,\n"
	v, err := ReadCSV([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) != 1 || v.Items[0].SecureNote == nil || val(v.Items[0].Notes) != "Body" || len(v.Folders) != 0 {
		t.Fatalf("organization export = %+v", v)
	}
}

func TestReadCSVLegacyLogin(t *testing.T) {
	data := "folder,favorite,type,name,login_uri,login_username,login_password\n" +
		"Work,1,Login,GitHub,https://github.com,alice,secret\n"
	v, err := ReadCSV([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) != 1 || v.Items[0].Login == nil || val(v.Items[0].Login.Password) != "secret" || v.Items[0].Login.TOTP != nil {
		t.Fatalf("legacy export = %+v", v)
	}
}

func TestReadCSVUnsupportedTypesAreSkipOnly(t *testing.T) {
	for _, kind := range []string{"card", "identity", "sshKey", "unknown", ""} {
		v, err := ReadCSV([]byte(csvHeader + ",," + kind + ",Example,,,0,,,,,\n"))
		if err != nil {
			t.Fatalf("type %q: %v", kind, err)
		}
		p := BuildPlan(v, nil, nil)
		if len(p.Entries) != 1 || !p.Entries[0].Unsupported || p.Entries[0].Action != ActionSkip || p.Entries[0].SetAction(ActionCreate) {
			t.Fatalf("type %q was not skip-only", kind)
		}
	}
}

func TestReadCSVQuotedHeaderAfterBOM(t *testing.T) {
	data := "\ufeff\"folder\"" + sampleCSV[len("folder"):]
	v, err := ReadCSV([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Folders) != 1 || v.Folders[0].Name != "Work" || val(v.Items[0].FolderID) != v.Folders[0].ID {
		t.Fatal("lost folder from quoted first column")
	}
}

func TestReadCSVRejectsInvalidExport(t *testing.T) {
	for _, data := range []string{
		"", "name,email\nAlice,alice@example.com\n", "type,name\nlogin,GitHub\n",
		"folder,type,name,login_uri,login_username,login_password\n",
		"collections,type,name,login_uri,login_username\n",
		csvHeader + ",,login,GitHub,,,0,,,alice",
		csvHeader + ",,login,GitHub,,,0,,,alice,\"unterminated,\n",
	} {
		if _, err := ReadCSV([]byte(data)); !errors.Is(err, ErrNotBitwardenCSV) {
			t.Fatalf("ReadCSV(%q) err = %v", data, err)
		}
	}
}
