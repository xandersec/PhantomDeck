package main

import "testing"

func TestCheckVPNProfile(t *testing.T) {
	ok := "client\ndev tun\nremote vpn.example.com 1337 udp\n# up /bin/sh\nsetenv opt block-outside-dns\n<ca>\nMIIB+abc/==\n</ca>\n"
	if err := checkVPNProfile([]byte(ok)); err != nil {
		t.Errorf("safe profile rejected: %v", err)
	}
	for _, bad := range []string{
		"up /tmp/x.sh", "  --up /tmp/x.sh", "\"up\" /tmp/x.sh", "\\up /tmp/x.sh", "plugin /tmp/x.so",
		"setenv opt plugin /tmp/x.so", "setenv opt setenv opt up x", "script-security 2",
		"management 127.0.0.1 1", "config /tmp/other", "client\r\nlog /etc/x\r\n", "\ufeffup x",
	} {
		if checkVPNProfile([]byte(bad)) == nil {
			t.Errorf("unsafe profile accepted: %q", bad)
		}
	}
}
