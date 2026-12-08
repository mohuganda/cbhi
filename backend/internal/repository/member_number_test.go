package repository

import "testing"

func TestEnrollmentMemberNumber(t *testing.T) {
	for _, tc := range []struct {
		nationality string
		schemeID    int64
		household   int
		suffix      string
		want        string
	}{
		{"Ugandan", 1, 1, "01", "UG010001-01"},
		{"Kenya", 1, 1, "02", "KE010001-02"},
		{"Tanzania", 104, 26, "03", "TZ1040026-03"},
		{"Democratic Republic of the Congo", 2, 1, "01", "CD020001-01"},
		{"", 1, 2, "01", "UG010002-01"},
	} {
		country, err := membershipCountryCode(tc.nationality)
		if err != nil {
			t.Fatal(err)
		}
		if got := formatEnrollmentMemberNumber(country, tc.schemeID, tc.household, tc.suffix); got != tc.want {
			t.Errorf("number = %q, want %q", got, tc.want)
		}
	}
}

func TestNextMemberSuffix(t *testing.T) {
	for _, tc := range []struct {
		name   string
		used   map[int]bool
		spouse bool
		want   string
	}{
		{"spouse", map[int]bool{1: true}, true, "02"},
		{"first dependant reserves spouse position", map[int]bool{1: true}, false, "03"},
		{"later spouse", map[int]bool{1: true, 3: true}, true, "02"},
		{"next dependant", map[int]bool{1: true, 2: true, 3: true}, false, "04"},
		{"additional spouse", map[int]bool{1: true, 2: true}, true, "03"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextMemberSuffix(tc.used, tc.spouse); got != tc.want {
				t.Fatalf("suffix = %q, want %q", got, tc.want)
			}
		})
	}
	used := map[int]bool{}
	for i := 1; i < 100; i++ {
		used[i] = true
	}
	if got := nextMemberSuffix(used, false); got != "100" {
		t.Fatalf("suffix after 99 = %q", got)
	}
}

func TestMemberSuffixPosition(t *testing.T) {
	for suffix, want := range map[string]int{"01": 1, "02": 2, "03": 3, "100": 100, "A": 1, "B": 2, "C": 3, "Z": 26, "AA": 27, "": 0, "bad": 0} {
		if got := memberSuffixPosition(suffix); got != want {
			t.Fatalf("position of %q = %d, want %d", suffix, got, want)
		}
	}
}
