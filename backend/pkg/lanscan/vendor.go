package lanscan

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strconv"
	"strings"
	"sync"
)

//go:generate go run ./internal/ouigen oui.txt.gz

var (
	// ouiData lists the makers of network cards by the first half of their MAC address, from the public IEEE
	// registry: "PREFIX<tab>Maker" lines, compressed.
	//
	//go:embed oui.txt.gz
	ouiData []byte

	// vendors reads the list once, when a scan first needs it.
	vendors = sync.OnceValue(func() map[string]string {
		reader, err := gzip.NewReader(bytes.NewReader(ouiData))
		if err != nil {
			return map[string]string{}
		}
		defer func() { _ = reader.Close() }()
		table := make(map[string]string, 40_000)
		scanner := bufio.NewScanner(reader)
		for scanner.Scan() {
			if prefix, name, ok := strings.Cut(scanner.Text(), "	"); ok {
				table[prefix] = name
			}
		}
		return table
	})
)

// vendorOf gives the maker of a network card, from its MAC address. A private address, which phones and tablets
// make up for each network, tells none.
func vendorOf(mac string) string {
	if privateMAC(mac) {
		return ""
	}
	digits := strings.ToUpper(strings.NewReplacer(":", "", "-", "", ".", "").Replace(mac))
	if len(digits) < 6 {
		return ""
	}
	return vendors()[digits[:6]]
}

// privateMAC tells a MAC address with the "locally administered" bit: one made up by the device rather than given
// by its maker, as phones and tablets do on each network they join.
func privateMAC(mac string) bool {
	if len(mac) < 2 {
		return false
	}
	first, err := strconv.ParseUint(mac[:2], 16, 8)
	return err == nil && first&0x02 != 0
}
