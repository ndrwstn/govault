package api

import "encoding/json"

// FieldRef addresses the same field in a wire body (*string) or its decrypted form (string).
type FieldRef[T any] struct {
	Name   string
	Value  *T
	Secret bool
}

type EncryptedBankAccount = BankAccount[*string]

type BankAccount[T string | *string] struct {
	BankName         T                          `json:"bankName"`
	NameOnAccount    T                          `json:"nameOnAccount"`
	AccountType      T                          `json:"accountType"`
	AccountNumber    T                          `json:"accountNumber"`
	RoutingNumber    T                          `json:"routingNumber"`
	BranchNumber     T                          `json:"branchNumber"`
	Pin              T                          `json:"pin"`
	SwiftCode        T                          `json:"swiftCode"`
	IBAN             T                          `json:"iban"`
	BankContactPhone T                          `json:"bankContactPhone"`
	Extra            map[string]json.RawMessage `json:"-"`
	Shape            Shape                      `json:"-"`
	invalid          json.RawMessage
}

func (b *BankAccount[T]) Fields() []FieldRef[T] {
	return []FieldRef[T]{
		{"bankName", &b.BankName, false},
		{"nameOnAccount", &b.NameOnAccount, false},
		{"accountType", &b.AccountType, false},
		{"accountNumber", &b.AccountNumber, true},
		{"routingNumber", &b.RoutingNumber, true},
		{"branchNumber", &b.BranchNumber, true},
		{"pin", &b.Pin, true},
		{"swiftCode", &b.SwiftCode, true},
		{"iban", &b.IBAN, true},
		{"bankContactPhone", &b.BankContactPhone, false},
	}
}

// Keep malformed wire bodies intact for the encrypted snapshot. Plain imports
// must fail instead of accepting a partially decoded item.
func (b *BankAccount[T]) UnmarshalJSON(data []byte) error {
	type alias BankAccount[T]
	var a alias
	if err := unmarshalNested(data, &a, &a.Extra, &a.Shape); err != nil {
		if _, wire := any(*new(T)).(*string); !wire {
			return err
		}
		a = alias{invalid: append(json.RawMessage(nil), data...)}
	}
	*b = BankAccount[T](a)
	return nil
}

func (b BankAccount[T]) MarshalJSON() ([]byte, error) {
	if b.invalid != nil {
		return b.invalid, nil
	}
	type alias BankAccount[T]
	return marshalNested(alias(b), b.Extra, b.Shape)
}

func (b *BankAccount[T]) Malformed() bool { return b.invalid != nil }

type EncryptedDriversLicense = DriversLicense[*string]

type DriversLicense[T string | *string] struct {
	FirstName        T                          `json:"firstName"`
	MiddleName       T                          `json:"middleName"`
	LastName         T                          `json:"lastName"`
	DateOfBirth      T                          `json:"dateOfBirth"`
	LicenseNumber    T                          `json:"licenseNumber"`
	IssuingCountry   T                          `json:"issuingCountry"`
	IssuingState     T                          `json:"issuingState"`
	IssueDate        T                          `json:"issueDate"`
	ExpirationDate   T                          `json:"expirationDate"`
	IssuingAuthority T                          `json:"issuingAuthority"`
	LicenseClass     T                          `json:"licenseClass"`
	Extra            map[string]json.RawMessage `json:"-"`
	Shape            Shape                      `json:"-"`
	invalid          json.RawMessage
}

func (b *DriversLicense[T]) Fields() []FieldRef[T] {
	return []FieldRef[T]{
		{"firstName", &b.FirstName, false},
		{"middleName", &b.MiddleName, false},
		{"lastName", &b.LastName, false},
		{"dateOfBirth", &b.DateOfBirth, false},
		{"licenseNumber", &b.LicenseNumber, true},
		{"issuingCountry", &b.IssuingCountry, false},
		{"issuingState", &b.IssuingState, false},
		{"issueDate", &b.IssueDate, false},
		{"expirationDate", &b.ExpirationDate, false},
		{"issuingAuthority", &b.IssuingAuthority, false},
		{"licenseClass", &b.LicenseClass, false},
	}
}

func (b *DriversLicense[T]) UnmarshalJSON(data []byte) error {
	type alias DriversLicense[T]
	var a alias
	if err := unmarshalNested(data, &a, &a.Extra, &a.Shape); err != nil {
		if _, wire := any(*new(T)).(*string); !wire {
			return err
		}
		a = alias{invalid: append(json.RawMessage(nil), data...)}
	}
	*b = DriversLicense[T](a)
	return nil
}

func (b DriversLicense[T]) MarshalJSON() ([]byte, error) {
	if b.invalid != nil {
		return b.invalid, nil
	}
	type alias DriversLicense[T]
	return marshalNested(alias(b), b.Extra, b.Shape)
}

func (b *DriversLicense[T]) Malformed() bool { return b.invalid != nil }

type EncryptedPassport = Passport[*string]

type Passport[T string | *string] struct {
	Surname                      T                          `json:"surname"`
	GivenName                    T                          `json:"givenName"`
	DateOfBirth                  T                          `json:"dateOfBirth"`
	Sex                          T                          `json:"sex"`
	BirthPlace                   T                          `json:"birthPlace"`
	Nationality                  T                          `json:"nationality"`
	IssuingCountry               T                          `json:"issuingCountry"`
	PassportNumber               T                          `json:"passportNumber"`
	PassportType                 T                          `json:"passportType"`
	NationalIdentificationNumber T                          `json:"nationalIdentificationNumber"`
	IssuingAuthority             T                          `json:"issuingAuthority"`
	IssueDate                    T                          `json:"issueDate"`
	ExpirationDate               T                          `json:"expirationDate"`
	Extra                        map[string]json.RawMessage `json:"-"`
	Shape                        Shape                      `json:"-"`
	invalid                      json.RawMessage
}

func (b *Passport[T]) Fields() []FieldRef[T] {
	return []FieldRef[T]{
		{"surname", &b.Surname, false},
		{"givenName", &b.GivenName, false},
		{"dateOfBirth", &b.DateOfBirth, false},
		{"sex", &b.Sex, false},
		{"birthPlace", &b.BirthPlace, false},
		{"nationality", &b.Nationality, false},
		{"issuingCountry", &b.IssuingCountry, false},
		{"passportNumber", &b.PassportNumber, true},
		{"passportType", &b.PassportType, false},
		{"nationalIdentificationNumber", &b.NationalIdentificationNumber, true},
		{"issuingAuthority", &b.IssuingAuthority, false},
		{"issueDate", &b.IssueDate, false},
		{"expirationDate", &b.ExpirationDate, false},
	}
}

func (b *Passport[T]) UnmarshalJSON(data []byte) error {
	type alias Passport[T]
	var a alias
	if err := unmarshalNested(data, &a, &a.Extra, &a.Shape); err != nil {
		if _, wire := any(*new(T)).(*string); !wire {
			return err
		}
		a = alias{invalid: append(json.RawMessage(nil), data...)}
	}
	*b = Passport[T](a)
	return nil
}

func (b Passport[T]) MarshalJSON() ([]byte, error) {
	if b.invalid != nil {
		return b.invalid, nil
	}
	type alias Passport[T]
	return marshalNested(alias(b), b.Extra, b.Shape)
}

func (b *Passport[T]) Malformed() bool { return b.invalid != nil }

func (t CipherType) ValidRecordBody(legacy, bank, license, passport bool) bool {
	if bank != (t == CipherTypeBankAccount) || license != (t == CipherTypeDriversLicense) || passport != (t == CipherTypePassport) {
		return false
	}
	return !legacy || !(bank || license || passport)
}
