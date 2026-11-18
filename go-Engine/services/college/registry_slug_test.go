package collegesvc

import (
	"testing"
)

func TestGenerateCollegeSlug(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"Aalborg University", "aalborg_university"},
		{"Åbo Akademi University", "abo_akademi_university"},
		{"Abdelmalek Essaâdi University", "abdelmalek_essaadi_university"},
		{"Abdullah Gül University", "abdullah_gul_university"},
		{"A'Sharqiyah University", "a_sharqiyah_university"},
		{"HEC Paris", "hec_paris"},
		{"  Harvard University  ", "harvard_university"},
		{"KPR Institute of Engineering and Technology", "kpr_institute_of_engineering_and_technology"},
		{"Université Paris-Saclay", "universite_paris_saclay"},
	}

	for _, tc := range cases {
		got := GenerateCollegeSlug(tc.input)
		if got != tc.expected {
			t.Errorf("GenerateCollegeSlug(%q) = %q; want %q", tc.input, got, tc.expected)
		}
	}
}
