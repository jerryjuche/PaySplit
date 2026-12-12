package store

import "testing"

func TestNormalizeRuleStatus(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"all", "", false},
		{"ALL", "", false},
		{" active ", RuleStatusActive, false},
		{"paused", RuleStatusPaused, false},
		{"draft", RuleStatusDraft, false},
		{"deleted", "", true},
	}
	for _, c := range cases {
		got, err := NormalizeRuleStatus(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("NormalizeRuleStatus(%q) err = nil, want error", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeRuleStatus(%q) err = %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("NormalizeRuleStatus(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRuleStatusFromActive(t *testing.T) {
	if got := RuleStatusFromActive(true); got != RuleStatusActive {
		t.Errorf("active rule = %q", got)
	}
	if got := RuleStatusFromActive(false); got != RuleStatusPaused {
		t.Errorf("inactive rule = %q", got)
	}
}

func TestKYCStatusMatchesDatabaseCheck(t *testing.T) {
	// users.kyc_status CHECK allows only these four values.
	allowed := map[string]bool{
		"unverified": true, "pending": true, "verified": true, "failed": true,
	}
	if !allowed[KYCStatusVerified] {
		t.Fatalf("KYCStatusVerified %q is not allowed by the database", KYCStatusVerified)
	}
}
