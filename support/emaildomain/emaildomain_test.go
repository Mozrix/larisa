package emaildomain

import "testing"

func TestIsReservedMatchesDocumentationAndTestDomains(t *testing.T) {
	cases := map[string]bool{
		"sari@example.com":           true,
		"Team@Example.ORG":           true,
		"user@example.net":           true,
		"user@shop.test":             true,
		"user@mail.invalid":          true,
		"user@app.localhost":         true,
		"user@printer.local":         true,
		"user@example.com.":          true,
		"sari@larisa.id":             false,
		"sari@notexample.com":        false,
		"sari@testing.example.co.id": false,
		"no-at-sign":                 false,
	}

	for email, want := range cases {
		if got := IsReserved(email); got != want {
			t.Errorf("IsReserved(%q) = %v, want %v", email, got, want)
		}
	}
}
