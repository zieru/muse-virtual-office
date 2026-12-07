package auth

import "testing"

func TestWebTokenAndConstantTimeEq(t *testing.T) {
	t1 := DeriveWebToken("rahasia123", "api-key")
	t2 := DeriveWebToken("rahasia123", "api-key")
	t3 := DeriveWebToken("salah", "api-key")
	if len(t1) != 64 {
		t.Fatalf("expected 64 hex chars, got %d", len(t1))
	}
	if !ConstantTimeEq(t1, t2) {
		t.Fatal("expected matching tokens to be equal")
	}
	if ConstantTimeEq(t1, t3) {
		t.Fatal("expected different tokens not to match")
	}
}

func TestUpsertEnvContent(t *testing.T) {
	sample := "APP_ENV=production\n# comment\nVOFFICE_API_KEY=\"abc\"\n"
	added := UpsertEnvContent(sample, "VOFFICE_WEB_PASSWORD", `pass"ku`)
	if added == "" || !containsAll(added, []string{"APP_ENV=production", `VOFFICE_API_KEY="abc"`, `VOFFICE_WEB_PASSWORD="pass\"ku"`}) {
		t.Fatalf("unexpected env content: %s", added)
	}
	replaced := UpsertEnvContent(added, "VOFFICE_WEB_PASSWORD", "baru2026")
	if !containsAll(replaced, []string{`VOFFICE_WEB_PASSWORD="baru2026"`}) {
		t.Fatalf("expected replaced password, got: %s", replaced)
	}
}

func containsAll(haystack string, needles []string) bool {
	for _, n := range needles {
		found := false
		for i := 0; i+len(n) <= len(haystack); i++ {
			if haystack[i:i+len(n)] == n {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
