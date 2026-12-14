package main

import "testing"

func TestListenURL(t *testing.T) {
	cases := map[string]string{
		":8080":          "http://localhost:8080",
		"127.0.0.1:8080": "http://127.0.0.1:8080",
		"0.0.0.0:9000":   "http://localhost:9000",
		"localhost:8080": "http://localhost:8080",
	}
	for addr, want := range cases {
		if got := listenURL(addr); got != want {
			t.Errorf("listenURL(%q) = %q, muốn %q", addr, got, want)
		}
	}
}
