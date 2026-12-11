// Package wol wakes a computer on the local network with a Wake-on-LAN "magic packet": six 0xFF bytes followed by the
// computer's MAC address sixteen times, sent as a UDP broadcast that the sleeping network card recognises.
package wol

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// LimitedBroadcast reaches every machine of the network the packet leaves on.
const LimitedBroadcast = "255.255.255.255"

// Ports the packet goes to: 9 ("discard") is the usual one, and some cards listen on 7 ("echo").
var ports = []int{9, 7}

// ParseMAC reads a MAC address written with colons, dashes, dots or nothing, in any case.
func ParseMAC(text string) (net.HardwareAddr, error) {
	clean := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(strings.TrimSpace(text))
	raw, err := hex.DecodeString(clean)
	if err != nil || len(raw) != 6 {
		return nil, fmt.Errorf("invalid MAC address %q", text)
	}
	return net.HardwareAddr(raw), nil
}

// Format writes a MAC address the way Nestor shows it: "AA:BB:CC:DD:EE:FF".
func Format(mac net.HardwareAddr) string {
	return strings.ToUpper(mac.String())
}

// MagicPacket builds the 102-byte packet that wakes the computer with this MAC address.
func MagicPacket(mac net.HardwareAddr) []byte {
	packet := bytes.Repeat([]byte{0xFF}, 6)
	for range 16 {
		packet = append(packet, mac...)
	}
	return packet
}

// Broadcasts lists where to send the packet: the whole local network, and also the usual /24 network of the
// computer's last known IPv4 address, which helps when the sender has several networks.
func Broadcasts(address string) []string {
	targets := []string{LimitedBroadcast}
	if ip := net.ParseIP(strings.TrimSpace(address)).To4(); ip != nil {
		targets = append(targets, net.IPv4(ip[0], ip[1], ip[2], 255).String())
	}
	return targets
}

// Send broadcasts the magic packet for this MAC address to every target and port. It only fails when no copy could be
// sent at all.
func Send(mac net.HardwareAddr, targets []string) error {
	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return fmt.Errorf("open socket: %w", err)
	}
	defer func() { _ = conn.Close() }()
	packet := MagicPacket(mac)
	var errs []error
	sent := 0
	for _, target := range targets {
		for _, port := range ports {
			addr, resolveErr := net.ResolveUDPAddr("udp4", net.JoinHostPort(target, strconv.Itoa(port)))
			if resolveErr != nil {
				errs = append(errs, resolveErr)
				continue
			}
			if _, writeErr := conn.WriteTo(packet, addr); writeErr != nil {
				errs = append(errs, fmt.Errorf("send to %s: %w", addr, writeErr))
				continue
			}
			sent++
		}
	}
	if sent == 0 {
		return errors.Join(append([]error{errors.New("the wake-up packet could not be sent")}, errs...)...)
	}
	return nil
}
