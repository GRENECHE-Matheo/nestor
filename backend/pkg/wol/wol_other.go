//go:build !linux

package wol

import "net"

func bindUDPToDevice(_ *net.UDPConn, _ string) error {
	return nil
}

func sendRawEthernet(_ interfaceRoute, _ []byte) (bool, error) {
	return false, nil
}
