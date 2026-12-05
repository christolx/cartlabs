package domain

import "testing"

func TestValidSlug(t *testing.T) {
	for slug, want := range map[string]bool{
		"basket": true, "market-basket-2": true, "": false, "Basket": false,
		"-basket": false, "basket-": false, "market--basket": false, "market basket": false,
	} {
		if got := ValidSlug(slug); got != want {
			t.Errorf("ValidSlug(%q) = %v, want %v", slug, got, want)
		}
	}
}
