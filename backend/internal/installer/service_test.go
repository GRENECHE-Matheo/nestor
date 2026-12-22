package installer

import "testing"

// A second copy of an app is refused unless asked: the copies are the app's own name and its numbered names only.
func TestIsCopy(t *testing.T) {
	cases := map[string]bool{
		"adguard-home":       true,
		"adguard-home-2":     true,
		"adguard-home-12":    true,
		"adguard-home-":      false,
		"adguard-home-sync":  false,
		"adguard-home-2-old": false,
		"adguard":            false,
	}
	for name, want := range cases {
		if got := isCopy(name, "adguard-home"); got != want {
			t.Errorf("isCopy(%q) = %v, want %v", name, got, want)
		}
	}
}
