package student

import "testing"

func TestMaskName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"A", "A*"},
		{"Ramji", "R***i"},
		{"Ramji Kumar", "R***i K***r"},
		{"  Ramji   Kumar  ", "R***i K***r"},
		{"李", "李*"},
	}
	for _, c := range cases {
		if got := maskName(c.in); got != c.want {
			t.Errorf("maskName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
