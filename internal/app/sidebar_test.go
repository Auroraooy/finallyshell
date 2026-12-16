package app

import "testing"

// A process's memory is a share of the server's; a server whose memory is
// not known yet shows a dash.
func TestMemShare(t *testing.T) {
	for _, c := range []struct {
		rss, total uint64
		want       string
	}{
		{0, 0, "-"},
		{1 << 20, 0, "-"},
		{0, 4 << 20, "0.0%"},
		{1 << 20, 4 << 20, "25.0%"},
		{36_802_560, 920_100_864, "4.0%"},
	} {
		if got := memShare(c.rss, c.total); got != c.want {
			t.Errorf("memShare(%d, %d) = %q, want %q", c.rss, c.total, got, c.want)
		}
	}
}
