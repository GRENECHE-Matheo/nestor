// Package lanscan finds the devices of the home network: their IP address, the address of their network card (MAC)
// and, when they give it, their name.
//
// It asks every address of the host's home networks for its NetBIOS name (one UDP packet to port 137, answered by
// Windows PCs). Sending it makes the host learn each device's MAC address, read next from the host's neighbour table.
// Devices without a NetBIOS name keep the name the home router gives them, if any.
//
// Each device is then described: the maker of its network card, from the public IEEE registry, and its kind (PC,
// phone, console, TV…), guessed from its name and maker. A device they say nothing of is asked a few well-known
// services, by opening and closing a connection (see portRules). No privilege is needed.
package lanscan

import (
	"bufio"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Device is a device that answered on the home network.
type Device struct {
	IP   string `json:"ip"`
	MAC  string `json:"mac"`
	Name string `json:"name,omitempty"`
	// Vendor is the maker of its network card, such as "MSI".
	Vendor string `json:"vendor,omitempty"`
	Kind   Kind   `json:"kind,omitempty"`
	Router bool   `json:"router,omitempty"`
	// Self is the host the scan runs on.
	Self bool `json:"self,omitempty"`
}

const (
	netbiosPort = 137
	// maxHosts bounds the addresses asked: four /24 home networks.
	maxHosts = 1024
	// answerWait is how long the answers are awaited after the last question.
	answerWait = 2 * time.Second
	// lookupTimeout bounds the name asked to the home router for one device.
	lookupTimeout = time.Second
	// neighbourTable is the host's table of the MAC addresses it learnt, on Linux.
	neighbourTable = "/proc/net/arp"
	// routeTable is the host's routing table, on Linux: its default routes lead to the home router.
	routeTable = "/proc/net/route"
)

var (
	// virtualInterfaces are the prefixes of interfaces that are not the home network: Docker, virtual machines, VPNs.
	virtualInterfaces = []string{"docker", "br-", "veth", "virbr", "vnet", "cni", "flannel", "cali", "tailscale", "wg", "zt", "tun", "tap"}

	errNoNetwork = errors.New("no home network found on this host")
)

// Scan finds the devices of the host's home networks.
func Scan(ctx context.Context) ([]Device, error) {
	hosts, selves := localHosts()
	if len(hosts) == 0 {
		return nil, errNoNetwork
	}
	names, err := askNames(ctx, hosts)
	if err != nil {
		return nil, err
	}
	neighbours, err := readNeighbours(neighbourTable)
	if err != nil {
		return nil, fmt.Errorf("read the neighbour table: %w", err)
	}

	wanted := make(map[string]bool, len(hosts))
	for _, host := range hosts {
		wanted[host.String()] = true
	}
	routers := readRouters(routeTable)
	devices := []Device{}
	for ip, mac := range neighbours {
		if wanted[ip] {
			devices = append(devices, Device{IP: ip, MAC: mac, Name: names[ip], Router: routers[ip]})
		}
	}
	nameFromRouter(ctx, devices)
	devices = append(devices, selves...)
	describe(ctx, devices, names)
	slices.SortFunc(devices, func(a, b Device) int {
		if (a.Name == "") != (b.Name == "") {
			return map[bool]int{true: 1, false: -1}[a.Name == ""]
		}
		return compareIP(a.IP, b.IP)
	})
	return devices, nil
}

// localHosts lists the addresses of the host's private IPv4 networks, a /24 at most per network, without the host,
// and the host itself on these networks.
func localHosts() ([]net.IP, []Device) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, nil
	}
	var hosts []net.IP
	var selves []Device
	seen := map[string]bool{}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || isVirtual(iface.Name) {
			continue
		}
		addrs, addrErr := iface.Addrs()
		if addrErr != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil || !ipNet.IP.IsPrivate() {
				continue
			}
			selves = append(selves, Device{IP: ipNet.IP.String(), MAC: strings.ToUpper(iface.HardwareAddr.String()), Self: true})
			for _, host := range hostsOf(ipNet) {
				if key := host.String(); !seen[key] && len(hosts) < maxHosts {
					seen[key] = true
					hosts = append(hosts, host)
				}
			}
		}
	}
	return hosts, selves
}

func isVirtual(name string) bool {
	return slices.ContainsFunc(virtualInterfaces, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
}

// hostsOf lists the addresses of a network but its own, its first and its last; a network larger than /24 is cut to
// the /24 around the address.
func hostsOf(ipNet *net.IPNet) []net.IP {
	own := ipNet.IP.To4()
	ones, _ := ipNet.Mask.Size()
	mask := ipNet.Mask
	if ones < 24 {
		mask = net.CIDRMask(24, 32)
	}
	network := own.Mask(mask)
	size := uint32(1) << (32 - max(ones, 24))
	start := binary.BigEndian.Uint32(network)
	hosts := make([]net.IP, 0, size)
	for offset := uint32(1); offset+1 < size; offset++ {
		ip := make(net.IP, 4)
		binary.BigEndian.PutUint32(ip, start+offset)
		if !ip.Equal(own) {
			hosts = append(hosts, ip)
		}
	}
	return hosts
}

// askNames sends a NetBIOS name question to every address and gathers the names given back.
func askNames(ctx context.Context, hosts []net.IP) (map[string]string, error) {
	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil, fmt.Errorf("open a UDP socket: %w", err)
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	for i, host := range hosts {
		// A refused or unreachable address is simply one that will not answer.
		_, _ = conn.WriteTo(nodeStatusQuery(uint16(i)), &net.UDPAddr{IP: host, Port: netbiosPort})
	}

	names := map[string]string{}
	if deadlineErr := conn.SetReadDeadline(time.Now().Add(answerWait)); deadlineErr != nil {
		return names, nil
	}
	buffer := make([]byte, 1500)
	for {
		n, from, readErr := conn.ReadFrom(buffer)
		if readErr != nil {
			return names, nil
		}
		udp, ok := from.(*net.UDPAddr)
		if !ok {
			continue
		}
		if name, found := parseNodeStatus(buffer[:n]); found {
			names[udp.IP.String()] = name
		}
	}
}

// nodeStatusQuery is a NetBIOS "node status" question for the wildcard name, which any Windows PC answers with its names.
func nodeStatusQuery(id uint16) []byte {
	query := make([]byte, 0, 50)
	query = binary.BigEndian.AppendUint16(query, id)
	query = append(query, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0) // no flags, one question
	query = append(query, 0x20)                         // the 16-byte name, encoded on 32 letters
	name := [16]byte{'*'}
	for _, b := range name {
		query = append(query, 'A'+b>>4, 'A'+b&0x0F)
	}
	return append(query, 0, 0, 0x21, 0, 1) // end of name, type NBSTAT, class IN
}

// parseNodeStatus reads the computer name in a node status answer: its unique name of type 0x00.
func parseNodeStatus(answer []byte) (string, bool) {
	if len(answer) < 12 || binary.BigEndian.Uint16(answer[6:8]) == 0 {
		return "", false
	}
	offset := 12
	for offset < len(answer) {
		length := int(answer[offset])
		if length == 0 {
			offset++
			break
		}
		if length&0xC0 == 0xC0 {
			offset += 2
			break
		}
		offset += 1 + length
	}
	offset += 10 // type, class, time to live, data length
	if offset >= len(answer) {
		return "", false
	}
	count := int(answer[offset])
	offset++
	for i := 0; i < count && offset+18 <= len(answer); i++ {
		entry := answer[offset : offset+18]
		offset += 18
		group := binary.BigEndian.Uint16(entry[16:18])&0x8000 != 0
		if entry[15] == 0x00 && !group {
			if name := strings.TrimRight(string(entry[:15]), " \x00"); name != "" {
				return name, true
			}
		}
	}
	return "", false
}

// readNeighbours reads the IP and MAC addresses the host learnt, from its neighbour table.
func readNeighbours(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	neighbours := map[string]string{}
	scanner := bufio.NewScanner(file)
	scanner.Scan() // header
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			continue
		}
		flags, parseErr := strconv.ParseUint(strings.TrimPrefix(fields[2], "0x"), 16, 32)
		mac := strings.ToUpper(fields[3])
		if parseErr != nil || flags&0x2 == 0 || mac == "00:00:00:00:00:00" {
			continue
		}
		neighbours[fields[0]] = mac
	}
	return neighbours, scanner.Err()
}

// readRouters reads the gateways of the host's default routes: the home router. A missing table gives none.
func readRouters(path string) map[string]bool {
	routers := map[string]bool{}
	file, err := os.Open(path)
	if err != nil {
		return routers
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Scan() // header
	for scanner.Scan() {
		// Iface Destination Gateway Flags ..., addresses in little-endian hexadecimal.
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 || fields[1] != "00000000" {
			continue
		}
		gateway, parseErr := strconv.ParseUint(fields[2], 16, 32)
		if parseErr != nil || gateway == 0 {
			continue
		}
		ip := make(net.IP, 4)
		binary.LittleEndian.PutUint32(ip, uint32(gateway))
		routers[ip.String()] = true
	}
	return routers
}

// nameFromRouter asks the home router, through reverse DNS, the name of the devices that gave none.
func nameFromRouter(ctx context.Context, devices []Device) {
	var wg sync.WaitGroup
	limit := make(chan struct{}, 16)
	for i := range devices {
		if devices[i].Name != "" {
			continue
		}
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			lookupCtx, cancel := context.WithTimeout(ctx, lookupTimeout)
			defer cancel()
			names, err := net.DefaultResolver.LookupAddr(lookupCtx, devices[i].IP)
			if err != nil || len(names) == 0 {
				return
			}
			if label, _, _ := strings.Cut(strings.TrimSuffix(names[0], "."), "."); label != "" && net.ParseIP(label) == nil {
				devices[i].Name = label
			}
		})
	}
	wg.Wait()
}

func compareIP(a, b string) int {
	ipA, ipB := net.ParseIP(a).To4(), net.ParseIP(b).To4()
	if ipA == nil || ipB == nil {
		return strings.Compare(a, b)
	}
	return cmp.Compare(binary.BigEndian.Uint32(ipA), binary.BigEndian.Uint32(ipB))
}

// describe tells each device's maker and kind. The devices their name, maker or Windows name say nothing of are
// asked which well-known services they answer on.
func describe(ctx context.Context, devices []Device, netbiosNames map[string]string) {
	var undecided []string
	for i := range devices {
		devices[i].Vendor = vendorOf(devices[i].MAC)
		_, answered := netbiosNames[devices[i].IP]
		if devices[i].Kind = surestKind(devices[i], answered); devices[i].Kind == "" {
			undecided = append(undecided, devices[i].IP)
		}
	}
	if len(undecided) == 0 {
		return
	}
	open := probe(ctx, undecided)
	for i := range devices {
		if devices[i].Kind == "" {
			devices[i].Kind = lastKind(devices[i], open[devices[i].IP])
		}
	}
}
