package computer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"syscall"
	"time"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/wol"
	"getarcane.dev/types/v3"
)

// LAN TCP SYN/RST completes in a few milliseconds; 350ms stays tolerant on Wi-Fi without stalling offline checks.
const probeTimeout = 350 * time.Millisecond

var (
	// Ports a PC commonly answers on: Windows file sharing and remote desktop, SSH, web. A port that refuses the
	// connection also proves the PC is on; a PC that is off does not answer at all.
	probePorts = []string{"445", "3389", "139", "135", "22", "5357", "80", "443"}

	hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)
)

// normalize checks what the user typed and writes it the way Nestor keeps it.
func normalize(input types.ComputerInput) (types.Computer, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 60 {
		return types.Computer{}, common.Classify(common.ErrValidation, errors.New("the name must have 1 to 60 characters"))
	}
	mac, err := wol.ParseMAC(input.MAC)
	if err != nil {
		return types.Computer{}, common.Classify(common.ErrValidation, err)
	}
	address := strings.TrimSpace(input.Address)
	if address != "" {
		if ip := net.ParseIP(address); ip != nil {
			if ip.To4() == nil || !ip.IsPrivate() {
				return types.Computer{}, common.Classify(common.ErrValidation, fmt.Errorf("address %q must be on the local network", address))
			}
			address = ip.String()
		} else if len(address) > 253 || !hostName.MatchString(address) || strings.EqualFold(address, "localhost") {
			return types.Computer{}, common.Classify(common.ErrValidation, fmt.Errorf("invalid address %q", address))
		}
	}
	return types.Computer{Name: name, MAC: wol.Format(mac), Address: address}, nil
}

// sameMAC reports whether another computer than skipID already has this MAC address.
func sameMAC(computers []types.Computer, mac, skipID string) bool {
	for _, c := range computers {
		if c.ID != skipID && strings.EqualFold(c.MAC, mac) {
			return true
		}
	}
	return false
}

// online tries the usual ports at once and reports whether the PC answered on any of them.
func online(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	answers := make(chan bool, len(probePorts))
	dialer := net.Dialer{}
	for _, port := range probePorts {
		go func() {
			conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(address, port))
			if err == nil {
				_ = conn.Close()
			}
			answers <- err == nil || refused(err)
		}()
	}
	for range probePorts {
		if <-answers {
			return true
		}
	}
	return false
}

// refused reports a connection the PC turned down, which it can only do while it is on.
func refused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(strings.ToLower(err.Error()), "refused")
}
