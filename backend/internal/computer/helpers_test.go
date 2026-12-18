package computer

import (
	"net"
	"testing"

	"getarcane.dev/types/v3"
)

func TestNormalize(t *testing.T) {
	got, err := normalize(types.ComputerInput{Name: "  PC du salon ", MAC: "aa-bb-cc-dd-ee-ff", Address: " 192.168.1.50 "})
	if err != nil {
		t.Fatal(err)
	}
	want := types.Computer{Name: "PC du salon", MAC: "AA:BB:CC:DD:EE:FF", Address: "192.168.1.50"}
	if got != want {
		t.Errorf("normalize = %+v, want %+v", got, want)
	}
	if _, hostErr := normalize(types.ComputerInput{Name: "PC", MAC: "AA:BB:CC:DD:EE:FF", Address: "pc-salon.local"}); hostErr != nil {
		t.Errorf("a host name should be accepted: %v", hostErr)
	}
	for _, bad := range []types.ComputerInput{
		{Name: "  ", MAC: "AA:BB:CC:DD:EE:FF"},
		{Name: "PC", MAC: "AA:BB"},
		{Name: "PC", MAC: "AA:BB:CC:DD:EE:FF", Address: "pas une adresse"},
		{Name: "PC", MAC: "AA:BB:CC:DD:EE:FF", Address: "127.0.0.1"},
		{Name: "PC", MAC: "AA:BB:CC:DD:EE:FF", Address: "169.254.169.254"},
		{Name: "PC", MAC: "AA:BB:CC:DD:EE:FF", Address: "8.8.8.8"},
		{Name: "PC", MAC: "AA:BB:CC:DD:EE:FF", Address: "localhost"},
	} {
		if _, badErr := normalize(bad); badErr == nil {
			t.Errorf("normalize(%+v) should fail", bad)
		}
	}
}

func TestSameMAC(t *testing.T) {
	computers := []types.Computer{{ID: "a", MAC: "AA:BB:CC:DD:EE:FF"}}
	if !sameMAC(computers, "aa:bb:cc:dd:ee:ff", "") {
		t.Error("the same MAC in another case should be found")
	}
	if sameMAC(computers, "AA:BB:CC:DD:EE:FF", "a") {
		t.Error("a computer is not a duplicate of itself")
	}
}

func TestOnline(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no local TCP:", err)
	}
	defer func() { _ = listener.Close() }()
	saved := probePorts
	defer func() { probePorts = saved }()

	_, port, _ := net.SplitHostPort(listener.Addr().String())
	probePorts = []string{port}
	if !online(t.Context(), "127.0.0.1") {
		t.Error("a machine accepting a connection is on")
	}

	// 192.0.2.0/24 is reserved for documentation: nothing ever answers there.
	probePorts = []string{"445"}
	if online(t.Context(), "192.0.2.1") {
		t.Error("an address that never answers is off")
	}
}
