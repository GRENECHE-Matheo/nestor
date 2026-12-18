//go:build linux

package wol

import (
	"fmt"
	"net"
	"syscall"
)

const etherTypeWoL = 0x0842

func bindUDPToDevice(conn *net.UDPConn, ifaceName string) error {
	if ifaceName == "" {
		return nil
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var bindErr error
	if controlErr := raw.Control(func(fd uintptr) {
		bindErr = syscall.BindToDevice(int(fd), ifaceName)
	}); controlErr != nil {
		return controlErr
	}
	return bindErr
}

// sendRawEthernet transmits a Layer-2 Wake-on-LAN frame (EtherType 0x0842) directly on the physical NIC.
// Switches and motherboards in S5 deep power-off accept this even when UDP broadcasts are filtered.
// Returns (true, nil) when transmitted, or (false, nil) when CAP_NET_RAW is unavailable so UDP still succeeds.
func sendRawEthernet(route interfaceRoute, magic []byte) (bool, error) {
	if route.index <= 0 || len(route.hwAddr) != 6 {
		return false, nil
	}
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW, int(htons(etherTypeWoL)))
	if err != nil {
		if err == syscall.EPERM || err == syscall.EACCES {
			return false, nil
		}
		return false, fmt.Errorf("open raw socket on %s: %w", route.name, err)
	}
	defer func() { _ = syscall.Close(fd) }()

	frame := make([]byte, 0, 14+len(magic))
	frame = append(frame, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF) // Ethernet broadcast
	frame = append(frame, route.hwAddr...)
	frame = append(frame, byte(etherTypeWoL>>8), byte(etherTypeWoL&0xFF))
	frame = append(frame, magic...)

	addr := &syscall.SockaddrLinklayer{
		Protocol: htons(etherTypeWoL),
		Ifindex:  route.index,
		Halen:    6,
		Addr:     [8]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF},
	}
	if sendErr := syscall.Sendto(fd, frame, 0, addr); sendErr != nil {
		return false, fmt.Errorf("send raw WoL on %s: %w", route.name, sendErr)
	}
	return true, nil
}

func htons(v uint16) uint16 {
	return (v << 8) | (v >> 8)
}
