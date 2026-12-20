package state

import (
	"errors"
	"strings"

	"github.com/txchen/govault/internal/vaultcore/api"
	"github.com/txchen/govault/internal/vaultcore/crypto"
)

type BankAccount = api.BankAccount[string]
type DriversLicense = api.DriversLicense[string]
type Passport = api.Passport[string]

var ErrInvalidCipherBody = errors.New("state: item body is missing, mismatched or unreadable")

func (c *Cipher) ValidRecordBody() bool {
	other := c.Login != nil || c.SecureNote != nil || c.Card != nil || c.Identity != nil || c.SSHKey != nil
	return c.Type.ValidRecordBody(other, c.BankAccount != nil, c.DriversLicense != nil, c.Passport != nil)
}

func (c *Cipher) RecordFields() []api.FieldRef[string] {
	switch c.Type {
	case api.CipherTypeBankAccount:
		if c.BankAccount != nil {
			return c.BankAccount.Fields()
		}
	case api.CipherTypeDriversLicense:
		if c.DriversLicense != nil {
			return c.DriversLicense.Fields()
		}
	case api.CipherTypePassport:
		if c.Passport != nil {
			return c.Passport.Fields()
		}
	}
	return nil
}

func (c *Cipher) RecordSubtitle() string {
	switch {
	case c.BankAccount != nil:
		if c.BankAccount.BankName != "" {
			return c.BankAccount.BankName
		}
		return c.BankAccount.NameOnAccount
	case c.DriversLicense != nil:
		d := c.DriversLicense
		return strings.TrimSpace(d.FirstName + " " + d.LastName)
	case c.Passport != nil:
		p := c.Passport
		return strings.TrimSpace(p.GivenName + " " + p.Surname)
	}
	return ""
}

func decryptRecord(c *Cipher, enc *api.EncryptedCipher, key *crypto.SymmetricKey) error {
	other := enc.Login != nil || enc.SecureNote != nil || enc.Card != nil || enc.Identity != nil || enc.SSHKey != nil
	if !enc.Type.ValidRecordBody(other, enc.BankAccount != nil, enc.DriversLicense != nil, enc.Passport != nil) {
		return ErrInvalidCipherBody
	}
	var fields []api.FieldRef[*string]
	switch {
	case enc.BankAccount != nil:
		b := enc.BankAccount
		if b.Malformed() {
			return ErrInvalidCipherBody
		}
		c.BankAccount = &BankAccount{Extra: cloneExtra(b.Extra), Shape: cloneShape(b.Shape)}
		fields = b.Fields()
	case enc.DriversLicense != nil:
		b := enc.DriversLicense
		if b.Malformed() {
			return ErrInvalidCipherBody
		}
		c.DriversLicense = &DriversLicense{Extra: cloneExtra(b.Extra), Shape: cloneShape(b.Shape)}
		fields = b.Fields()
	case enc.Passport != nil:
		b := enc.Passport
		if b.Malformed() {
			return ErrInvalidCipherBody
		}
		c.Passport = &Passport{Extra: cloneExtra(b.Extra), Shape: cloneShape(b.Shape)}
		fields = b.Fields()
	default:
		return nil
	}
	for i, f := range c.RecordFields() {
		value, err := decryptOptional(*fields[i].Value, key)
		if err != nil {
			c.BankAccount, c.DriversLicense, c.Passport = nil, nil, nil
			return ErrInvalidCipherBody
		}
		*f.Value = value
	}
	return nil
}

func encryptRecord(c *Cipher, p *api.CipherPayload, key *crypto.SymmetricKey, sl *sealer) error {
	var fields []api.FieldRef[*string]
	switch {
	case c.BankAccount != nil:
		b := c.BankAccount
		p.BankAccount = &api.EncryptedBankAccount{Extra: sl.keep(b.Extra), Shape: cloneShape(b.Shape)}
		fields = p.BankAccount.Fields()
	case c.DriversLicense != nil:
		b := c.DriversLicense
		p.DriversLicense = &api.EncryptedDriversLicense{Extra: sl.keep(b.Extra), Shape: cloneShape(b.Shape)}
		fields = p.DriversLicense.Fields()
	case c.Passport != nil:
		b := c.Passport
		p.Passport = &api.EncryptedPassport{Extra: sl.keep(b.Extra), Shape: cloneShape(b.Shape)}
		fields = p.Passport.Fields()
	default:
		return nil
	}
	for i, f := range c.RecordFields() {
		value, err := encryptOptional(*f.Value, key)
		if err != nil {
			return err
		}
		*fields[i].Value = value
	}
	return nil
}
