package lanscan

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKindFromName(t *testing.T) {
	cases := map[string]Kind{
		"s25-de-matheo":            KindPhone,
		"redmi-note-10s-de-armand": KindPhone,
		"iPhone-de-Paul":           KindPhone,
		"Galaxy-Tab-S9":            KindTablet,
		"iPad":                     KindTablet,
		"DESKTOP-4F2K9QJ":          KindComputer,
		"LAPTOP-8H3L2MN":           KindLaptop,
		"MacBook-Air-de-Lea":       KindLaptop,
		"pc-portable-salon":        KindLaptop,
		"PS5-123":                  KindConsole,
		"Nintendo-Switch":          KindConsole,
		"Freebox-Player":           KindTV,
		"Chromecast":               KindTV,
		"LGwebOSTV":                KindTV,
		"freebox-server":           KindRouter,
		"HP4A2B3C":                 KindPrinter,
		"EPSON123456":              KindPrinter,
		"DS920":                    KindServer,
		"raspberrypi":              KindServer,
		"homeassistant":            KindServer,
		"Sonos-Salon":              KindSpeaker,
		"Echo-Dot":                 KindSpeaker,
		"ESP_3A1F2C":               KindSmart,
		"shellyplug-s-1A2B3C":      KindSmart,
		"ipcam-entree":             KindCamera,
		"Xbox":                     KindConsole,
		"lan":                      "",
		"":                         "",
	}
	for name, want := range cases {
		require.Equal(t, want, kindFromName(name), name)
	}
}

func TestKindFromVendor(t *testing.T) {
	require.Equal(t, KindComputer, kindFromVendor("MSI"))
	require.Equal(t, KindServer, kindFromVendor("Raspberry Pi Foundation"))
	require.Equal(t, KindTV, kindFromVendor("Sagemcom Broadband"))
	require.Equal(t, KindConsole, kindFromVendor("PlayStation"))
	require.Equal(t, Kind(""), kindFromVendor("Apple"))
	require.Equal(t, Kind(""), kindFromVendor(""))
}

func TestVendorOf(t *testing.T) {
	require.Equal(t, "MSI", vendorOf("34:5A:60:12:34:56"))
	require.Equal(t, "Nintendo", vendorOf("00-09-BF-12-34-56"))
	// A private address, made up by a phone, tells no maker.
	require.Empty(t, vendorOf("CA:83:4B:0E:DD:2E"))
	require.Empty(t, vendorOf("12"))
}

func TestGuessKind(t *testing.T) {
	require.Equal(t, KindRouter, surestKind(Device{Router: true, Name: "lan"}, false))
	require.Equal(t, KindServer, surestKind(Device{Self: true}, false))
	// The name wins over the maker: a Raspberry Pi named after a TV is a TV.
	require.Equal(t, KindTV, surestKind(Device{Name: "salon-tv", Vendor: "Raspberry Pi"}, false))
	require.Equal(t, KindComputer, surestKind(Device{Vendor: "MSI"}, false))
	require.Equal(t, KindComputer, surestKind(Device{Name: "BUREAU"}, true))
	require.Equal(t, Kind(""), surestKind(Device{Name: "BUREAU"}, false))

	require.Equal(t, KindPhone, lastKind(Device{MAC: "3C:2E:FF:00:00:01"}, map[int]bool{62078: true}))
	require.Equal(t, KindPrinter, lastKind(Device{}, map[int]bool{22: true, 9100: true}))
	require.Equal(t, KindComputer, lastKind(Device{}, map[int]bool{445: true}))
	require.Equal(t, KindPhone, lastKind(Device{MAC: "CA:83:4B:0E:DD:2E"}, nil))
	require.Equal(t, Kind(""), lastKind(Device{MAC: "34:5A:60:12:34:56"}, nil))
}
