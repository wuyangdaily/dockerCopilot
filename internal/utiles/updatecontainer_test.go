package utiles

import "testing"

func TestPanelBool(t *testing.T) {
	cases := []struct {
		value    interface{}
		fallback bool
		want     bool
	}{
		{true, false, true},
		{false, true, false},
		{"true", false, true},
		{"off", true, false},
		{"0", true, false},
		{"yes", false, true},
		{nil, true, true},
		{"garbage", true, true},
		{1, false, false},
	}
	for _, c := range cases {
		if got := panelBool(c.value, c.fallback); got != c.want {
			t.Errorf("panelBool(%#v, %v) = %v, want %v", c.value, c.fallback, got, c.want)
		}
	}
}
