package lanscan

import (
	"regexp"
	"strings"
)

type (
	// Kind is what a device is, guessed from its name, the maker of its network card and the services it answers on.
	Kind string

	// nameRule tells a kind from the words of a device's name: whole words, or phrases of several.
	nameRule struct {
		words   *regexp.Regexp
		kind    Kind
		phrases []string
	}

	// portRule tells a kind from a service a device answers on.
	portRule struct {
		kind Kind
		port int
	}
)

const (
	KindRouter   Kind = "router"
	KindServer   Kind = "server"
	KindComputer Kind = "computer"
	KindLaptop   Kind = "laptop"
	KindPhone    Kind = "phone"
	KindTablet   Kind = "tablet"
	KindConsole  Kind = "console"
	KindTV       Kind = "tv"
	KindPrinter  Kind = "printer"
	KindSpeaker  Kind = "speaker"
	KindCamera   Kind = "camera"
	// KindSmart is a connected object: a plug, a bulb, a vacuum cleaner…
	KindSmart Kind = "smart"
)

var (
	// nameRules are tried in order: the first that matches wins, so "freebox-player" is a TV before "freebox" is a box.
	nameRules = []nameRule{
		{
			kind: KindTV,
			words: words(`[a-z0-9]*tv`, "televiseur", "television", "bravia", "chromecast", "roku", "shield", "webos", "tizen",
				"mibox", "stb", "decodeur", "oqee"),
			phrases: []string{
				"fire-tv", "apple-tv", "android-tv", "google-tv", "smart-tv", "freebox-player", "freebox-mini", "tv-box",
				"mi-box",
			},
		},
		{
			kind:    KindConsole,
			words:   words("playstation", "ps3", "ps4", "ps5", "xbox", "xboxone", "nintendo", "wii", "wiiu", "steamdeck"),
			phrases: []string{"steam-deck", "nintendo-switch"},
		},
		{
			kind:    KindTablet,
			words:   words("ipad", "tablet", "tablette", "tab", "kindle", "mediapad", "matepad", "galaxytab"),
			phrases: []string{"galaxy-tab", "fire-hd"},
		},
		{
			kind: KindLaptop,
			words: words("laptop", "notebook", `[a-z]*book[a-z0-9]*`, "thinkpad", "ideapad", "xps", "latitude", "elitebook",
				"probook", "surface", "inspiron", "aspire", "zephyrus", "legion", "predator", "katana", "gram"),
			phrases: []string{"pc-portable", "ordi-portable", "ordinateur-portable"},
		},
		{
			kind: KindPhone,
			words: words("iphone", "android", "galaxy", "redmi", "xiaomi", "poco", "pixel", "oneplus", "huawei", "honor",
				"oppo", "realme", "vivo", "motorola", "moto", "nokia", "fairphone", "smartphone", "telephone", "phone",
				`zflip\d*`, `zfold\d*`, `(s|a|m|z|note)\d{1,2}(ultra|plus|fe|e|5g)?`),
		},
		{
			kind: KindPrinter,
			words: words("printer", "imprimante", "epson", "canon", "brother", "officejet", "deskjet", "laserjet", "envy",
				"xerox", "kyocera", "lexmark", "ricoh", "mfc", "dcp", "pixma", "ecotank", `hp[0-9a-f]{6}`, `npi[0-9a-f]{6}`,
				`(epson|canon|brn|brw)[0-9a-f]{6,12}`),
		},
		{
			kind: KindCamera,
			words: words(`(ip)?cam(era)?\d*`, "webcam", "ezviz", "reolink", "hikvision", "dahua", "imou", "arlo", "blink",
				"doorbell", "sonnette"),
		},
		{
			kind: KindSpeaker,
			words: words("echo", "alexa", "sonos", "homepod", "speaker", "enceinte", "bose", "jbl", "nesthub", "nestmini",
				"googlehome", "marshall"),
			phrases: []string{"google-home", "nest-mini", "nest-audio", "nest-hub", "echo-dot"},
		},
		{
			kind: KindSmart,
			words: words("esp", "esp32", "esp8266", "espressif", `shelly[a-z0-9]*`, "tasmota", "tuya", "hue", "sonoff",
				"meross", "wled", "zigbee", "thermostat", "netatmo", "roomba", "vacuum", "aspirateur", "roborock", "dreame",
				"ecovacs", "nuki", "plug", "prise", "smartplug", "bulb", "ampoule", "switchbot", "wiz", "nanoleaf", "tado",
				"somfy", "tydom", "linky"),
		},
		{
			kind: KindRouter,
			words: words("router", "routeur", "gateway", "livebox", "freebox", "bbox", "neufbox", "box", "repeater",
				"repeteur", "extender", "mesh", "deco", "orbi", "fritzbox", "fritz", "borne", "switch", "unifi", "eero",
				"airport"),
			phrases: []string{"freebox-server", "freebox-delta", "freebox-pop"},
		},
		{
			kind: KindServer,
			words: words("nas", "synology", "diskstation", "qnap", "raspberry", "raspberrypi", "rpi", `pi\d?`, "server",
				"serveur", "srv", "unraid", "truenas", "freenas", "proxmox", "pve", "homeassistant", "hassio",
				"openmediavault", "omv", "nuc", `ds\d{3,4}`, `rs\d{3,4}`),
			phrases: []string{"home-assistant"},
		},
		{
			kind: KindComputer,
			words: words("desktop", "pc", "ordi", "ordinateur", "imac", "macmini", "macpro", "mac", "workstation", "tower",
				"tour", "gaming", "fixe", "windows", "win10", "win11"),
			phrases: []string{"mac-mini", "mac-pro"},
		},
	}

	// vendorKinds are the makers whose network cards go in one kind of device only. Box makers come as TVs: the
	// box itself is the home router, so another of their devices is the TV decoder.
	vendorKinds = map[string]Kind{
		"nintendo": KindConsole, "playstation": KindConsole,
		"epson": KindPrinter, "brother": KindPrinter, "canon": KindPrinter, "kyocera": KindPrinter, "lexmark": KindPrinter,
		"xerox": KindPrinter, "ricoh": KindPrinter, "konica minolta": KindPrinter,
		"synology": KindServer, "qnap": KindServer, "raspberry pi": KindServer, "asustor": KindServer,
		"ubiquiti": KindRouter, "netgear": KindRouter, "avm": KindRouter, "zyxel": KindRouter, "mikrotik": KindRouter,
		"eero": KindRouter, "linksys": KindRouter,
		"sagemcom": KindTV, "arcadyan": KindTV, "technicolor": KindTV, "freebox": KindTV,
		"roku": KindTV, "vizio": KindTV, "hisense": KindTV, "tcl": KindTV, "lg": KindTV,
		"sonos": KindSpeaker, "bose": KindSpeaker,
		"hikvision": KindCamera, "dahua": KindCamera, "reolink": KindCamera, "arlo": KindCamera,
		"espressif": KindSmart, "tuya": KindSmart, "shelly": KindSmart, "philips hue": KindSmart, "itead": KindSmart,
		"meross": KindSmart, "roborock": KindSmart, "ecovacs": KindSmart, "irobot": KindSmart, "netatmo": KindSmart,
		"nanoleaf": KindSmart, "lifx": KindSmart, "telink": KindSmart,
		"msi": KindComputer, "asus": KindComputer, "gigabyte": KindComputer, "asrock": KindComputer,
		"elitegroup": KindComputer, "biostar": KindComputer, "dell": KindComputer, "lenovo": KindComputer,
		"acer": KindComputer, "intel": KindComputer, "realtek": KindComputer, "foxconn": KindComputer,
		"pegatron": KindComputer, "framework": KindComputer,
		"liteon": KindLaptop, "azurewave": KindLaptop, "quanta": KindLaptop, "compal": KindLaptop, "wistron": KindLaptop,
		"clevo": KindLaptop, "universal global scientific": KindLaptop,
	}

	// portRules are asked in order, to the devices nothing else told: the first service answered wins.
	portRules = []portRule{
		{port: 62078, kind: KindPhone},   // iPhone and iPad sync service
		{port: 9100, kind: KindPrinter},  // raw printing
		{port: 631, kind: KindPrinter},   // internet printing
		{port: 8009, kind: KindTV},       // Chromecast and Google TV
		{port: 1400, kind: KindSpeaker},  // Sonos
		{port: 554, kind: KindCamera},    // video streams
		{port: 3389, kind: KindComputer}, // Windows remote desktop
		{port: 445, kind: KindComputer},  // Windows file sharing
		{port: 135, kind: KindComputer},  // Windows services
		{port: 548, kind: KindComputer},  // Mac file sharing
		{port: 22, kind: KindServer},     // remote shell
	}

	nameSeparators = regexp.MustCompile(`[^a-z0-9]+`)
)

// words matches a whole word of a name against a list of words, each a regular expression.
func words(list ...string) *regexp.Regexp {
	return regexp.MustCompile(`^(` + strings.Join(list, "|") + `)$`)
}

// kindFromName guesses a kind from a device's name, such as "s25-de-matheo" or "DESKTOP-4F2K9QJ".
func kindFromName(name string) Kind {
	tokens := nameSeparators.Split(strings.ToLower(name), -1)
	joined := "-" + strings.Join(tokens, "-") + "-"
	for _, rule := range nameRules {
		for _, phrase := range rule.phrases {
			if strings.Contains(joined, "-"+phrase+"-") {
				return rule.kind
			}
		}
		for _, token := range tokens {
			if token != "" && rule.words.MatchString(token) {
				return rule.kind
			}
		}
	}
	return ""
}

// kindFromVendor guesses a kind from the maker of a device's network card, when it makes one kind of device only:
// "Raspberry Pi Foundation" is found under "raspberry pi".
func kindFromVendor(vendor string) Kind {
	name := strings.ToLower(vendor)
	for name != "" {
		if kind, ok := vendorKinds[name]; ok {
			return kind
		}
		cut := strings.LastIndexByte(name, ' ')
		if cut < 0 {
			break
		}
		name = name[:cut]
	}
	return ""
}

// kindFromPorts guesses a kind from the services a device answered on.
func kindFromPorts(open map[int]bool) Kind {
	for _, rule := range portRules {
		if open[rule.port] {
			return rule.kind
		}
	}
	return ""
}

// surestKind puts together the surest clues: the device's role, its name, its maker, a Windows name answered.
func surestKind(device Device, answeredNetBIOS bool) Kind {
	switch {
	case device.Router:
		return KindRouter
	case device.Self:
		return KindServer
	}
	if kind := kindFromName(device.Name); kind != "" {
		return kind
	}
	if kind := kindFromVendor(device.Vendor); kind != "" {
		return kind
	}
	if answeredNetBIOS {
		return KindComputer
	}
	return ""
}

// lastKind is for the devices the surest clues say nothing of: the services they answer on, and last a private MAC
// address, which phones and tablets use.
func lastKind(device Device, open map[int]bool) Kind {
	if kind := kindFromPorts(open); kind != "" {
		return kind
	}
	if privateMAC(device.MAC) {
		return KindPhone
	}
	return ""
}
