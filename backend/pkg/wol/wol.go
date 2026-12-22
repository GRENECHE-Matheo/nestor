// Package wol wakes a computer on the local network with a Wake-on-LAN "magic packet": six 0xFF bytes followed by the
// computer's MAC address sixteen times, sent as a UDP broadcast that the sleeping network card recognises.
package wol

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

type interfaceRoute struct {
	name      string
	localIP   net.IP
	broadcast net.IP
	hwAddr    net.HardwareAddr
	index     int
}

const (
	// LimitedBroadcast reaches every machine of the network the packet leaves on.
	LimitedBroadcast = "255.255.255.255"
	burstCount       = 3
	burstDelay       = 15 * time.Millisecond
)

var (
	// Ports the packet goes to: 9 ("discard") is the usual one, and some cards listen on 7 ("echo").
	ports = []int{9, 7}

	// virtualInterfacePrefixes skips Docker, VM and VPN interfaces so WoL goes out the real LAN NICs.
	virtualInterfacePrefixes = []string{
		"docker", "br-", "veth", "virbr", "vnet", "cni", "flannel", "cali",
		"tailscale", "wg", "zt", "tun", "tap", "lo",
	}

	// virtualMACPrefixes marks hypervisor/container NICs that can never be woken over a physical LAN.
	virtualMACPrefixes = []string{
		"00:15:5D", // Hyper-V / WSL
		"00:50:56", // VMware
		"00:0C:29", // VMware
		"00:05:69", // VMware
		"08:00:27", // VirtualBox
		"0A:00:27", // VirtualBox Host-Only
		"02:42:",   // Docker bridge
		"52:54:00", // QEMU / KVM
	}
)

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

// IsVirtualMAC reports whether a MAC belongs to a known virtual adapter (Hyper-V/WSL, VMware, VirtualBox, Docker, QEMU).
func IsVirtualMAC(mac net.HardwareAddr) bool {
	formatted := Format(mac)
	if formatted == "00:00:00:00:00:00" {
		return true
	}
	return slices.ContainsFunc(virtualMACPrefixes, func(prefix string) bool {
		return strings.HasPrefix(formatted, prefix)
	})
}

// MagicPacket builds the 102-byte packet that wakes the computer with this MAC address.
func MagicPacket(mac net.HardwareAddr) []byte {
	packet := bytes.Repeat([]byte{0xFF}, 6)
	for range 16 {
		packet = append(packet, mac...)
	}
	return packet
}

// Broadcasts lists where to send the packet: the whole local network, and also the /24 broadcast of the computer's last
// known private IPv4 address (never public or loopback addresses).
func Broadcasts(address string) []string {
	targets := []string{LimitedBroadcast}
	if ip := net.ParseIP(strings.TrimSpace(address)).To4(); ip != nil && ip.IsPrivate() {
		targets = append(targets, net.IPv4(ip[0], ip[1], ip[2], 255).String())
	}
	return targets
}

func isVirtualInterface(name string) bool {
	lower := strings.ToLower(name)
	return slices.ContainsFunc(virtualInterfacePrefixes, func(prefix string) bool {
		return strings.HasPrefix(lower, prefix)
	})
}

// physicalRoutes enumerates active non-virtual private IPv4 interfaces and computes each interface's real directed
// subnet broadcast address (ip | ^mask), so WoL reaches the LAN even on multihomed hosts or non-/24 subnets.
func physicalRoutes() []interfaceRoute {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var routes []interfaceRoute
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagBroadcast == 0 || isVirtualInterface(iface.Name) {
			continue
		}
		addrs, addrErr := iface.Addrs()
		if addrErr != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || !ip4.IsPrivate() || len(ipNet.Mask) != net.IPv4len {
				continue
			}
			bcast := make(net.IP, net.IPv4len)
			for i := range net.IPv4len {
				bcast[i] = ip4[i] | ^ipNet.Mask[i]
			}
			key := ip4.String() + "->" + bcast.String()
			if !seen[key] {
				seen[key] = true
				routes = append(routes, interfaceRoute{
					name:      iface.Name,
					index:     iface.Index,
					hwAddr:    iface.HardwareAddr,
					localIP:   ip4,
					broadcast: bcast,
				})
			}
		}
	}
	return routes
}

func wantsBroadcastFanout(targets []string) bool {
	if len(targets) == 0 {
		return true
	}
	for _, target := range targets {
		if target == LimitedBroadcast {
			return true
		}
		if ip := net.ParseIP(strings.TrimSpace(target)).To4(); ip != nil && ip[3] == 255 {
			return true
		}
	}
	return false
}

func sendViaSocket(localIP net.IP, ifaceName string, packet []byte, dests []string) (int, []error) {
	var localAddr *net.UDPAddr
	if localIP != nil {
		localAddr = &net.UDPAddr{IP: localIP, Port: 0}
	}
	conn, err := net.ListenUDP("udp4", localAddr)
	if err != nil {
		return 0, []error{fmt.Errorf("open socket on %v: %w", localIP, err)}
	}
	defer func() { _ = conn.Close() }()
	// Best-effort SO_BINDTODEVICE on Linux so 255.255.255.255 leaves this exact LAN NIC instead of the default route.
	_ = bindUDPToDevice(conn, ifaceName)

	var errs []error
	sent := 0
	for _, dest := range dests {
		for _, port := range ports {
			addr, resolveErr := net.ResolveUDPAddr("udp4", net.JoinHostPort(dest, strconv.Itoa(port)))
			if resolveErr != nil {
				errs = append(errs, resolveErr)
				continue
			}
			if _, writeErr := conn.WriteToUDP(packet, addr); writeErr != nil {
				errs = append(errs, fmt.Errorf("send to %s: %w", addr, writeErr))
				continue
			}
			sent++
		}
	}
	return sent, errs
}

// Send broadcasts the magic packet for this MAC address to every target and port, binding per physical LAN interface
// when broadcasting so multihomed Linux/Docker hosts always transmit onto the home network, and repeating in a short
// burst so switches/NICs do not miss a single frame. It only fails when no copy could be sent at all.
func Send(mac net.HardwareAddr, targets []string) error {
	packet := MagicPacket(mac)
	fanout := wantsBroadcastFanout(targets)
	var routes []interfaceRoute
	if fanout {
		routes = physicalRoutes()
	}

	repeats := 1
	if fanout {
		repeats = burstCount
	}

	var errs []error
	sent := 0
	for attempt := range repeats {
		if attempt > 0 {
			time.Sleep(burstDelay)
		}
		// 1. Send bound to each physical LAN interface: raw Ethernet (0x0842) when permitted + directed & limited UDP broadcast.
		for _, route := range routes {
			if ok, rawErr := sendRawEthernet(route, packet); ok {
				sent++
			} else if rawErr != nil {
				errs = append(errs, rawErr)
			}
			dests := []string{route.broadcast.String(), LimitedBroadcast}
			n, routeErrs := sendViaSocket(route.localIP, route.name, packet, dests)
			sent += n
			errs = append(errs, routeErrs...)
		}
		// 2. Also send to any explicit targets on the default route (plus any discovered subnet broadcasts).
		explicit := slices.Clone(targets)
		for _, route := range routes {
			bcast := route.broadcast.String()
			if !slices.Contains(explicit, bcast) {
				explicit = append(explicit, bcast)
			}
		}
		n, explicitErrs := sendViaSocket(nil, "", packet, explicit)
		sent += n
		errs = append(errs, explicitErrs...)
	}

	if sent == 0 {
		return errors.Join(append([]error{errors.New("the wake-up packet could not be sent")}, errs...)...)
	}
	return nil
}
