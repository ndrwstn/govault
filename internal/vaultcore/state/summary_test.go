package state

import (
	"testing"
	"time"

	"github.com/txchen/govault/internal/vaultcore/api"
)

func TestCardExpiry(t *testing.T) {
	now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.FixedZone("UTC+9", 9*3600))
	for _, tc := range []struct {
		month, year string
		want        CardExpiry
		expired     bool
	}{
		{"02", "2026", CardExpiry{2, 2026, -31 * 24 * time.Hour}, true},
		{"03", "2026", CardExpiry{3, 2026, 0}, true},
		{" 4 ", " 26 ", CardExpiry{4, 2026, 30 * 24 * time.Hour}, false},
		{"", "2026", CardExpiry{12, 2026, 275 * 24 * time.Hour}, false},
		{"13", "2026", CardExpiry{}, false},
		{"0", "2026", CardExpiry{}, false},
		{"bad", "2026", CardExpiry{}, false},
		{"1", "bad", CardExpiry{}, false},
		{"1", "", CardExpiry{}, false},
		{"", "", CardExpiry{}, false},
	} {
		c := Card{ExpMonth: tc.month, ExpYear: tc.year}
		if got := c.Expiry(now); got != tc.want || got.Expired() != tc.expired {
			t.Errorf("%q/%q: got %+v (expired %v), want %+v (expired %v)", tc.month, tc.year, got, got.Expired(), tc.want, tc.expired)
		}
	}
}

func TestSummaryFlagsExpiredCards(t *testing.T) {
	c := &Cipher{Type: api.CipherTypeCard, Card: &Card{ExpMonth: "1", ExpYear: "2001"}}
	if !summarizeCipher(c).CardExpired {
		t.Fatal("expired card not flagged")
	}
	c.Card.ExpYear = "9999"
	if summarizeCipher(c).CardExpired {
		t.Fatal("valid card flagged as expired")
	}
}

func TestSummaryFlagsPasskeys(t *testing.T) {
	with := &Cipher{ID: "a", Type: api.CipherTypeLogin, Login: &Login{Fido2Credentials: []Fido2Credential{{CredentialID: "c"}}}}
	without := &Cipher{ID: "b", Type: api.CipherTypeLogin, Login: &Login{Username: "u"}}
	if !summarizeCipher(with).HasPasskey || summarizeCipher(without).HasPasskey {
		t.Fatal("HasPasskey does not follow the login's passkeys")
	}
}
