package export

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/txchen/govault/internal/vaultcore/api"
)

// ErrNotBitwardenCSV means the data is not a Bitwarden CSV export.
var ErrNotBitwardenCSV = errors.New("The file is not a Bitwarden CSV export.")

// ReadCSV reads bw's CSV export into a Vault, as written by
// `gv export --format csv` and Bitwarden's export. Folders get synthetic
// IDs by name, and items get row IDs for error messages; the import plan
// matches folders by name and items by type, name and username.
func ReadCSV(data []byte) (*Vault, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	header, err := r.Read()
	if err != nil {
		return nil, ErrNotBitwardenCSV
	}
	col := map[string]int{}
	for i, h := range header {
		h = strings.TrimSpace(h)
		if _, duplicate := col[h]; duplicate || h == "" {
			return nil, ErrNotBitwardenCSV
		}
		col[h] = i
	}
	_, hasFolder := col["folder"]
	_, hasFavorite := col["favorite"]
	_, hasCollections := col["collections"]
	if !hasCollections && (!hasFolder || !hasFavorite) {
		return nil, ErrNotBitwardenCSV
	}
	for _, name := range []string{"type", "name", "login_uri", "login_username", "login_password"} {
		if _, ok := col[name]; !ok {
			return nil, ErrNotBitwardenCSV
		}
	}
	get := func(row []string, name string) string {
		if i, ok := col[name]; ok {
			return row[i]
		}
		return ""
	}
	v := &Vault{fromCSV: true}
	folderIDs := map[string]string{}
	for n := 2; ; n++ {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ErrNotBitwardenCSV
		}
		it := Item{ID: fmt.Sprintf("row %d", n), Name: get(row, "name")}
		switch strings.ToLower(strings.TrimSpace(get(row, "type"))) {
		case "note":
			it.Type, it.SecureNote = api.CipherTypeSecureNote, &SecureNote{}
		case "login":
			it.Type = api.CipherTypeLogin
			l := &Login{Username: opt(get(row, "login_username")), Password: opt(get(row, "login_password")), TOTP: opt(get(row, "login_totp"))}
			for _, u := range strings.Split(get(row, "login_uri"), ",") {
				if u = strings.TrimSpace(u); u != "" {
					l.URIs = append(l.URIs, URI{URI: opt(u)})
				}
			}
			it.Login = l
		default:
			v.Items = append(v.Items, it)
			continue
		}
		it.Notes = opt(get(row, "notes"))
		it.Favorite = get(row, "favorite") == "1"
		it.Reprompt, _ = strconv.Atoi(get(row, "reprompt"))
		if t, err := time.Parse(time.RFC3339Nano, get(row, "archivedDate")); err == nil {
			it.ArchivedDate = &t
		}
		if folder := get(row, "folder"); folder != "" {
			id, ok := folderIDs[folder]
			if !ok {
				id = fmt.Sprintf("csv-folder-%d", len(folderIDs))
				folderIDs[folder] = id
				v.Folders = append(v.Folders, Folder{ID: id, Name: folder})
			}
			it.FolderID = &id
		}
		if fields := get(row, "fields"); fields != "" {
			for _, line := range strings.Split(fields, "\n") {
				name, value, _ := strings.Cut(line, ": ")
				it.Fields = append(it.Fields, Field{Name: opt(name), Value: opt(value)})
			}
		}
		v.Items = append(v.Items, it)
	}
	return v, nil
}
