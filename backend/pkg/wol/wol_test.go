package wol

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestParseMAC(t *testing.T) {
	for _, text := range []string{"AA:BB:CC:DD:EE:FF", "aa-bb-cc-dd-ee-ff", "aabb.ccdd.eeff", " AABBCCDDEEFF "} {
		mac, err := ParseMAC(text)
		if err != nil {
			t.Fatalf("ParseMAC(%q): %v", text, err)
		}
		if got := Format(mac); got != "AA:BB:CC:DD:EE:FF" {
			t.Errorf("ParseMAC(%q) = %s", text, got)
		}
	}
	for _, text := range []string{"", "AA:BB:CC:DD:EE", "AA:BB:CC:DD:EE:FF:00", "ZZ:BB:CC:DD:EE:FF"} {
		if _, err := ParseMAC(text); err == nil {
			t.Errorf("ParseMAC(%q) should fail", text)
		}
	}
}

func TestMagicPacket(t *testing.T) {
	mac, _ := ParseMAC("01:23:45:67:89:AB")
	packet := MagicPacket(mac)
	if len(packet) != 102 {
		t.Fatalf("packet length = %d, want 102", len(packet))
	}
	if !bytes.Equal(packet[:6], bytes.Repeat([]byte{0xFF}, 6)) {
		t.Errorf("packet does not start with six 0xFF bytes")
	}
	for i := range 16 {
		if !bytes.Equal(packet[6+i*6:12+i*6], mac) {
			t.Fatalf("repetition %d of the MAC address is wrong", i)
		}
	}
}

func TestBroadcasts(t *testing.T) {
	if got := Broadcasts(""); len(got) != 1 || got[0] != LimitedBroadcast {
		t.Errorf("Broadcasts(\"\") = %v", got)
	}
	if got := Broadcasts("nas.local"); len(got) != 1 {
		t.Errorf("a host name adds no network: %v", got)
	}
	got := Broadcasts("192.168.1.50")
	if len(got) != 2 || got[1] != "192.168.1.255" {
		t.Errorf("Broadcasts(192.168.1.50) = %v", got)
	}
	if pub := Broadcasts("8.8.8.8"); len(pub) != 1 {
		t.Errorf("public IPs must not add a broadcast target: %v", pub)
	}
	virt, _ := ParseMAC("00:15:5D:01:02:03")
	if !IsVirtualMAC(virt) {
		t.Errorf("Hyper-V MAC should be detected as virtual")
	}
	phys, _ := ParseMAC("D8:BB:C1:44:55:66")
	if IsVirtualMAC(phys) {
		t.Errorf("physical NIC MAC should not be detected as virtual")
	}
}

func TestSendReachesTheTarget(t *testing.T) {
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no local UDP:", err)
	}
	defer func() { _ = listener.Close() }()
	// Send to the listener's port instead of 9/7, which a test cannot bind.
	saved := ports
	ports = []int{listener.LocalAddr().(*net.UDPAddr).Port}
	defer func() { ports = saved }()

	mac, _ := ParseMAC("01:23:45:67:89:AB")
	if sendErr := Send(mac, []string{"127.0.0.1"}); sendErr != nil {
		t.Fatal(sendErr)
	}
	_ = listener.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 200)
	n, _, err := listener.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf[:n], MagicPacket(mac)) {
		t.Errorf("received %d bytes that are not the magic packet", n)
	}
}
