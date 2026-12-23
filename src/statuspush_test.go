package main

import "testing"

func TestPhoneStateOf(t *testing.T) {
	for _, c := range []struct {
		e    phoneEntry
		s, v string
	}{
		{phoneEntry{WriteStatus: "written", WrittenVoucher: "141"}, "written", "141"},
		{phoneEntry{Done: true}, "typed", ""},
		{phoneEntry{WriteStatus: "unknown"}, "", ""},
		{phoneEntry{}, "", ""},
	} {
		if s, v := phoneStateOf(c.e); s != c.s || v != c.v {
			t.Errorf("%+v: %q %q", c.e, s, v)
		}
	}
}
