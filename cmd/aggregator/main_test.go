package main

import "testing"

func TestPublicAddress(t *testing.T) {
	for _, tc := range []struct{ flag, want string }{
		{"", "box:9443"},
		{"viy.example.com:1", "viy.example.com:1"},
	} {
		if got, err := publicAddress(tc.flag, ":9443", "box"); err != nil || got != tc.want {
			t.Errorf("%q: %q %v", tc.flag, got, err)
		}
	}
	for _, bad := range []string{"nope", ":1", "host:", "a b:1", "x:1\ntoken: y"} {
		if got, err := publicAddress(bad, ":9443", "box"); err == nil {
			t.Errorf("%q accepted as %q", bad, got)
		}
	}
}

// A listener bound to one address is only reachable there, not by the machine name.
func TestPublicAddressUsesBoundHost(t *testing.T) {
	for grpcAddr, want := range map[string]string{
		"100.64.0.1:9443": "100.64.0.1:9443", "[fd00::1]:9443": "[fd00::1]:9443",
		"0.0.0.0:9443": "box:9443", "[::]:9443": "box:9443",
	} {
		if got, err := publicAddress("", grpcAddr, "box"); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", grpcAddr, got, err, want)
		}
	}
}

func TestIsLoopback(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:8080": true, "localhost:8080": true, "[::1]:8080": true,
		":8080": false, "0.0.0.0:8080": false, "100.64.0.1:8080": false,
	} {
		if isLoopback(addr) != want {
			t.Errorf("%s", addr)
		}
	}
}
