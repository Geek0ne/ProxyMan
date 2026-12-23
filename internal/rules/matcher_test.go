package rules

import "testing"

func TestMatcherDomainAndSuffixBoundaries(t *testing.T) {
	m := NewMatcher()
	r1, err := ParseRule("DOMAIN-SUFFIX,example.com,direct")
	if err != nil {
		t.Fatalf("ParseRule failed: %v", err)
	}
	r2, err := ParseRule("DOMAIN,api.proxy.org,proxy")
	if err != nil {
		t.Fatalf("ParseRule failed: %v", err)
	}
	r3, err := ParseRule("IP-CIDR,192.168.0.0/16,direct")
	if err != nil {
		t.Fatalf("ParseRule failed: %v", err)
	}
	r4, err := ParseRule("MATCH,proxy")
	if err != nil {
		t.Fatalf("ParseRule failed: %v", err)
	}
	m.AddRule(r1)
	m.AddRule(r2)
	m.AddRule(r3)
	m.AddRule(r4)

	cases := []struct {
		dest string
		want string
	}{
		{"example.com", "direct"},
		{"sub.EXAMPLE.com", "direct"},
		{"notexample.com", "proxy"}, // must not match example.com suffix
		{"api.proxy.org", "proxy"},
		{"192.168.1.10", "direct"},
		{"8.8.8.8", "proxy"},
	}
	for _, tc := range cases {
		if got := m.Match(tc.dest); got != tc.want {
			t.Errorf("Match(%q) = %q, want %q", tc.dest, got, tc.want)
		}
	}
}
