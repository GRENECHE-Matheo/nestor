package lanscan

import (
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNodeStatusQuery(t *testing.T) {
	query := nodeStatusQuery(7)
	require.Len(t, query, 50)
	require.Equal(t, uint16(7), binary.BigEndian.Uint16(query[0:2]))
	require.Equal(t, "CKAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", string(query[13:45]))
	require.Equal(t, []byte{0, 0, 0x21, 0, 1}, query[45:])
}

func nodeStatusAnswer(entries ...[18]byte) []byte {
	answer := []byte{0, 7, 0x84, 0, 0, 0, 0, 1, 0, 0, 0, 0}
	answer = append(answer, nodeStatusQuery(0)[12:46]...)
	answer = append(answer, 0, 0x21, 0, 1, 0, 0, 0, 0, 0, byte(1+18*len(entries)))
	answer = append(answer, byte(len(entries)))
	for _, entry := range entries {
		answer = append(answer, entry[:]...)
	}
	return answer
}

func entry(name string, suffix byte, group bool) [18]byte {
	var e [18]byte
	copy(e[:15], []byte(name + "               ")[:15])
	e[15] = suffix
	if group {
		e[16] = 0x80
	}
	return e
}

func TestParseNodeStatus(t *testing.T) {
	name, ok := parseNodeStatus(nodeStatusAnswer(entry("WORKGROUP", 0x00, true), entry("PC-SALON", 0x20, false), entry("PC-SALON", 0x00, false)))
	require.True(t, ok)
	require.Equal(t, "PC-SALON", name)

	_, ok = parseNodeStatus(nodeStatusAnswer(entry("WORKGROUP", 0x00, true)))
	require.False(t, ok)
	_, ok = parseNodeStatus([]byte{1, 2, 3})
	require.False(t, ok)
}

func TestReadNeighbours(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arp")
	table := "IP address       HW type     Flags       HW address            Mask     Device\n" +
		"192.168.1.50     0x1         0x2         aa:bb:cc:dd:ee:01     *        eth0\n" +
		"192.168.1.51     0x1         0x0         00:00:00:00:00:00     *        eth0\n" +
		"192.168.1.1      0x1         0x2         aa:bb:cc:dd:ee:02     *        eth0\n"
	require.NoError(t, os.WriteFile(path, []byte(table), 0o600))

	neighbours, err := readNeighbours(path)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"192.168.1.50": "AA:BB:CC:DD:EE:01", "192.168.1.1": "AA:BB:CC:DD:EE:02"}, neighbours)
}

func TestHostsOf(t *testing.T) {
	hosts := hostsOf(&net.IPNet{IP: net.IPv4(192, 168, 1, 14).To4(), Mask: net.CIDRMask(24, 32)})
	require.Len(t, hosts, 253)
	require.Equal(t, "192.168.1.1", hosts[0].String())
	require.Equal(t, "192.168.1.254", hosts[len(hosts)-1].String())
	require.NotContains(t, hosts, net.IPv4(192, 168, 1, 14).To4())

	// A larger network is cut to the /24 around the address.
	hosts = hostsOf(&net.IPNet{IP: net.IPv4(10, 0, 5, 9).To4(), Mask: net.CIDRMask(16, 32)})
	require.Len(t, hosts, 253)
	require.Equal(t, "10.0.5.1", hosts[0].String())
}

func TestIsVirtual(t *testing.T) {
	require.True(t, isVirtual("docker0"))
	require.True(t, isVirtual("br-1a2b3c"))
	require.True(t, isVirtual("veth9f8e"))
	require.False(t, isVirtual("eth0"))
	require.False(t, isVirtual("enp3s0"))
	require.False(t, isVirtual("wlan0"))
}

func TestReadRouters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "route")
	table := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"enp2s0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"enp2s0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n"
	require.NoError(t, os.WriteFile(path, []byte(table), 0o600))
	require.Equal(t, map[string]bool{"192.168.1.1": true}, readRouters(path))
	require.Empty(t, readRouters(filepath.Join(t.TempDir(), "absent")))
}
