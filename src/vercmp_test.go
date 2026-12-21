package main

import "testing"

func TestVerNum169(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.168", "1.161", 1},
		{"1.161", "1.168", -1},
		{"1.168", "1.168", 0},
		{"1.168.3", "1.168", 1},
		{"1.168", "1.168.1", -1},
		{"1.94", "1.161", -1},
		{"1.170", "1.169", 1},
		{"1.169-beta", "1.169", 0},
		{"2.0", "1.999", 1},
	}
	for _, c := range cases {
		got := verNum(c.a) - verNum(c.b)
		switch {
		case c.want > 0 && got <= 0:
			t.Fatalf("%s vs %s: expected newer", c.a, c.b)
		case c.want < 0 && got >= 0:
			t.Fatalf("%s vs %s: expected older", c.a, c.b)
		case c.want == 0 && got != 0:
			t.Fatalf("%s vs %s: expected same", c.a, c.b)
		}
		if r := verRelation(c.a, c.b); (c.want > 0 && r != "newer") || (c.want < 0 && r != "older") || (c.want == 0 && r != "same") {
			t.Fatalf("%s vs %s: relation %q", c.a, c.b, r)
		}
	}
}
