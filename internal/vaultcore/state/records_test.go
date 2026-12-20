package state

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/txchen/govault/internal/vaultcore/api"
	"github.com/txchen/govault/internal/vaultcore/crypto"
)

// Recorded SDK vectors: bitwarden/sdk-internal@69320d3, crates/bitwarden-vault/src/cipher/{bank_account,drivers_license,passport}.rs.
func TestRecordSDKVectors(t *testing.T) {
	data, err := os.ReadFile("testdata/record_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		Key, Body string
		Encrypted api.EncryptedCipher
		Plain     map[string]string
	}
	if err = json.Unmarshal(data, &vectors); err != nil || len(vectors) != 3 {
		t.Fatalf("vectors: %v", err)
	}
	for _, v := range vectors {
		t.Run(v.Body, func(t *testing.T) {
			raw, err := base64.StdEncoding.DecodeString(v.Key)
			if err != nil {
				t.Fatal(err)
			}
			key, err := crypto.SymmetricKeyFromBytes(raw)
			if err != nil {
				t.Fatal(err)
			}
			defer key.Zero()
			check := func(enc *api.EncryptedCipher) *Cipher {
				t.Helper()
				c, err := decryptCipher(enc, key)
				if err != nil {
					t.Fatal(err)
				}
				got := map[string]string{}
				for _, f := range c.RecordFields() {
					got[f.Name] = *f.Value
				}
				if len(got) == 0 || !maps.Equal(got, v.Plain) {
					t.Fatalf("incorrect SDK values: %v", got)
				}
				return c
			}
			c := check(&v.Encrypted)
			payload, err := encryptCipherPayload(c, key)
			if err != nil {
				t.Fatal(err)
			}
			wire, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			var again api.EncryptedCipher
			if err = json.Unmarshal(wire, &again); err != nil {
				t.Fatal(err)
			}
			check(&again)
		})
	}
}

func TestRecordShapeAndExtra(t *testing.T) {
	raw := []byte(`{"Type":6,"BankAccount":{"BankName":null,"Pin":"","IBAN":null,"future":{"v":[1,true]}}}`)
	var enc api.EncryptedCipher
	if err := json.Unmarshal(raw, &enc); err != nil {
		t.Fatal(err)
	}
	if len(enc.Extra) != 0 || len(enc.BankAccount.Extra) != 1 {
		t.Fatal("recognized properties retained as extras")
	}
	key, err := crypto.SymmetricKeyFromBytes(make([]byte, 64))
	if err != nil {
		t.Fatal(err)
	}
	defer key.Zero()
	c, err := decryptCipher(&enc, key)
	if err != nil {
		t.Fatal(err)
	}
	edited := cloneCipher(c)
	edited.BankAccount.Pin = " 0042 "
	payload, err := encryptCipherPayload(edited, key)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`"BankAccount"`, `"Pin"`, `"IBAN"`, `"BankName"`, `"branchNumber"`, " 0042 "} {
		if bytes.Contains(wire, []byte(bad)) {
			t.Fatalf("unexpected %s in %s", bad, wire)
		}
	}
	for _, good := range []string{`"bankName":null`, `"iban":null`, `"pin":"2.`, `"future":{"v":[1,true]}`} {
		if !bytes.Contains(wire, []byte(good)) {
			t.Fatalf("missing %s in %s", good, wire)
		}
	}
}

func TestMalformedRecordDoesNotBreakSync(t *testing.T) {
	raw := []byte(`{"ciphers":[{"id":"broken","type":7,"driversLicense":{"licenseNumber":42}},{"id":"ok","type":2,"secureNote":{"type":0}}]}`)
	key, err := crypto.SymmetricKeyFromBytes(make([]byte, 64))
	if err != nil {
		t.Fatal(err)
	}
	defer key.Zero()
	view, err := OpenVault(raw, key)
	if err != nil {
		t.Fatal(err)
	}
	defer view.Close()
	if len(view.Unreadable) != 1 || view.Unreadable[0] != "broken" || len(view.Ciphers) != 2 || !view.Ciphers[0].ReadOnly || view.Ciphers[1].ID != "ok" {
		t.Fatal("expected read-only header and intact neighbor")
	}
	enc, _ := view.PersonalEncrypted()
	saved, err := json.Marshal(enc)
	if err != nil || !bytes.Contains(saved, []byte(`"licenseNumber":42`)) {
		t.Fatal("malformed wire body lost from snapshot")
	}
}

func TestRecordSearchAllowlist(t *testing.T) {
	vault := map[string]*Cipher{
		"b": {ID: "b", Type: api.CipherTypeBankAccount, BankAccount: &BankAccount{BankName: "Northwind", AccountNumber: "private1", RoutingNumber: "private2", BranchNumber: "private3", Pin: "private4", IBAN: "private5", SwiftCode: "private6"}},
		"d": {ID: "d", Type: api.CipherTypeDriversLicense, DriversLicense: &DriversLicense{LicenseNumber: "private7", IssuingAuthority: "Authority"}},
		"p": {ID: "p", Type: api.CipherTypePassport, Passport: &Passport{PassportNumber: "private8", NationalIdentificationNumber: "private9", Nationality: "Nationality"}},
	}
	for _, hidden := range []bool{false, true} {
		for _, c := range vault {
			c.HidePassword = hidden
		}
		if matches := found(vault, "private"); len(matches) != 0 {
			t.Fatalf("matched protected fields: %v", matches)
		}
		for _, q := range []string{"northwind", "authority", "nationality"} {
			if len(found(vault, q)) != 1 {
				t.Errorf("no match for %s", q)
			}
		}
	}
}

func TestServiceRecordKeyChange(t *testing.T) {
	env := newVaultTestEnv(t)
	sealed, _ := json.Marshal(mustEncString(t, "old secret", env.cipherKey))
	extra := map[string]json.RawMessage{"futurePlain": json.RawMessage(`"keep"`), "futureSealed": sealed}
	number := mustEncString(t, "00042", env.cipherKey)
	records := []api.EncryptedCipher{
		{ID: "bankAccount", Type: api.CipherTypeBankAccount, BankAccount: &api.EncryptedBankAccount{AccountNumber: &number, Extra: extra}},
		{ID: "driversLicense", Type: api.CipherTypeDriversLicense, DriversLicense: &api.EncryptedDriversLicense{LicenseNumber: &number, Extra: extra}},
		{ID: "passport", Type: api.CipherTypePassport, Passport: &api.EncryptedPassport{PassportNumber: &number, Extra: extra}},
	}
	for _, record := range records {
		record.Key = &env.encCKey
		record.Name = mustEncString(t, record.ID, env.cipherKey)
		env.ciphers[record.ID] = record
	}
	svc := loggedInTestService(t, env)
	for _, record := range records {
		t.Run(record.ID, func(t *testing.T) {
			c, err := svc.GetCipher(record.ID)
			if err != nil {
				t.Fatal(err)
			}
			c.Name += " renamed"
			saved, err := svc.SaveCipher(t.Context(), c)
			if err != nil {
				t.Fatal(err)
			}
			sameJSON(t, "same-key edit", obj(t, env.body(t)[record.ID])["futureSealed"], string(sealed))
			saved.ID, saved.Key = "", nil
			cloned, err := svc.SaveCipher(t.Context(), saved)
			if err != nil {
				t.Fatal(err)
			}
			body := obj(t, env.body(t)[record.ID])
			sameJSON(t, "plaintext", body["futurePlain"], `"keep"`)
			if _, ok := body["futureSealed"]; ok {
				t.Fatal("clone contains old-key ciphertext")
			}
			if !slices.ContainsFunc(cloned.RecordFields(), func(f api.FieldRef[string]) bool { return *f.Value == "00042" }) {
				t.Fatal("clone lost its number")
			}
		})
	}
}

func TestRecordIsolationAndRejectedCreate(t *testing.T) {
	env := newVaultTestEnv(t)
	env.oldServer = true
	env.ciphers["broken"] = api.EncryptedCipher{ID: "broken", Type: api.CipherTypePassport, Passport: &api.EncryptedPassport{PassportNumber: new("not encrypted")}}
	svc := loggedInTestService(t, env)
	before := svc.BackupData()
	if len(before.Unreadable) != 1 || before.Unreadable[0] != "broken" || len(before.Ciphers) < 2 {
		t.Fatal("corrupt body was not isolated")
	}
	if _, err := svc.SaveCipher(context.Background(), &Cipher{Type: api.CipherTypeBankAccount, Passport: &Passport{}}); !errors.Is(err, ErrInvalidCipherBody) {
		t.Fatalf("invalid body: %v", err)
	}
	_, err := svc.SaveCipher(context.Background(), &Cipher{Type: api.CipherTypeBankAccount, Name: "Checking", BankAccount: &BankAccount{Pin: "0001"}})
	if err == nil || !strings.Contains(err.Error(), "unsupported cipher type") {
		t.Fatalf("server rejection: %v", err)
	}
	if len(svc.AllCiphers()) != len(before.Ciphers) || env.hasCipher("c-created") {
		t.Fatal("rejected create changed vault")
	}
	if _, err := svc.GetCipher("c-created"); !errors.Is(err, ErrCipherNotFound) {
		t.Fatal("rejected create cached")
	}
}
