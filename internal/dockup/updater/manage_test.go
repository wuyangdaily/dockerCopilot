package updater

import "testing"

func TestDedupePorts(t *testing.T) {
	cases := map[string]string{
		"*:7080→80/tcp, :::7080→80/tcp":                               "7080→80/tcp",
		"*:25774→25774/tcp, 27777/tcp, 36888/tcp, :::25774→25774/tcp": "25774→25774/tcp, 27777/tcp, 36888/tcp",
		"127.0.0.1:8080→80/tcp":                                       "8080→80/tcp",
		"27777/tcp":                                                   "27777/tcp",
	}
	for in, want := range cases {
		if got := dedupePorts(in); got != want {
			t.Errorf("dedupePorts(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatInterval(t *testing.T) {
	if got := formatInterval(12 * 60 * 60 * 1e9); got != "12 小时" {
		t.Errorf("got %q", got)
	}
	if got := formatInterval(0); got != "已关闭" {
		t.Errorf("got %q", got)
	}
}
