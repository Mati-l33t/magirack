package main

import "testing"

func TestLocalAddress(t *testing.T) {
	for listen, want := range map[string]string{
		":8420": "http://127.0.0.1:8420", "0.0.0.0:80": "http://127.0.0.1:80", "[::]:8420": "http://127.0.0.1:8420", "192.0.2.4:8420": "http://192.0.2.4:8420", "nonsense": "",
	} {
		if got, err := localAddress(listen); got != want || (err != nil) != (want == "") {
			t.Errorf("%q: got %q, %v", listen, got, err)
		}
	}
}
