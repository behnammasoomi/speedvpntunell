package version

import "testing"

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.1.4", "0.1.3", 1},
		{"0.1.3", "v0.1.3", 0},
		{"0.1.3", "0.1.4", -1},
		{"0.1.10", "0.1.9", 1},
		{"1.0", "0.9.9", 1},
		{"0.1.1-dev", "0.1.1", -1},
		{"0.1.1", "0.1.1-dev", 1},
		{"0.1.1-dev", "0.1.0", 1},
		{"0.1.1-dev.2", "0.1.1-dev.1", 1},
		{"0.1.1+build5", "0.1.1", 0},
		{"bad", "worse", -1},
	}
	for _, tc := range cases {
		if got := Compare(tc.a, tc.b); got != tc.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
