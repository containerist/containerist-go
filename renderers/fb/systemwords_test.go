package fb

import (
	"strings"
	"testing"
)

// systemFloor is a SYSTEM floor's block without the producer's words.
func systemFloor(selected, extra string) string {
	return "CTN: screen-systems\nselected: \"" + selected + "\"\nname: \"games\"\nfocus: \"left\"\npanelIndex: 0\n" +
		"status:\n  - label: \"Wi-Fi:\"\n    value: \"not connected\"\n" + extra + "---\n"
}

// The SYSTEM panels draw the producer's words: the same words draw the same
// pixels as the renderer's own (an older producer's block), other words
// draw other pixels.
func TestSystemPanelsDrawTheProducersWords(t *testing.T) {
	for _, tc := range []struct {
		name, selected, base, same, other string
	}{
		{"tower header", "os", "", `systemLabel: "SYSTEM"` + "\n", `systemLabel: "SYSTEMS"` + "\n"},
		{"landing", "os", "mode: \"Cartridge mode\"\nmodeFallback: \"no RAM\"\nsettingsDirty: 1\n",
			"osLabel: \"OS:\"\nosNameDefault: \"RetroPie\"\nmodeLine: \"Cartridge mode (RAM mode failed: no RAM)\"\nsettingsNote: \"Settings: not saved (boot cartridge out)\"\n",
			"osLabel: \"OS:\"\nosNameDefault: \"RetroPie\"\nmodeLine: \"Cartridge mode (fell back: no RAM)\"\nsettingsNote: \"Settings: not saved (boot cartridge out)\"\n"},
		{"landing os name", "os", "", "osNameDefault: \"RetroPie\"\n", "osNameDefault: \"Linux\"\n"},
		{"power", "os:poweroff", "canReboot: 1\n",
			"powerTitle: \"POWER OFF\"\npowerLines:\n  - text: \"Press > to power off or reboot.\"\n  - text: \"Pull the cartridge only once\"\n  - text: \"the screen is dark.\"\n",
			"powerTitle: \"POWER OFF\"\npowerLines:\n  - text: \"Press > to power off.\"\n  - text: \"Pull the cartridge only once\"\n  - text: \"the screen is dark.\"\n"},
		{"powering off", "os:poweroff", "poweringOff: 1\n",
			"powerTitle: \"POWERING OFF\"\npowerLines:\n  - text: \"Wait for the screen to go dark,\"\n  - text: \"then pull the cartridge.\"\n",
			"powerTitle: \"POWERING OFF\"\npowerLines:\n  - text: \"Wait for the screen to go dark.\"\n"},
		{"eject released", "os:eject", "cartState: \"released\"\ncartName: \"PL4Y\"\n",
			"ejectTitle: \"PULL OUT THE CARTRIDGE\"\nejectLines:\n  - text: \"PL4Y ejected. It is safe to remove now.\"\n",
			"ejectTitle: \"PULL OUT THE CARTRIDGE\"\nejectLines:\n  - text: \"It is safe to remove now.\"\n"},
		{"eject absent", "os:eject", "cartState: \"absent\"\n", "ejectTitle: \"INSERT A CARTRIDGE\"\n", "ejectTitle: \"INSERT ONE\"\n"},
		{"connect hotspot", "os:connect", "connectSsid: \"RooK-1A2B\"\nconnectUrl: \"http://10.42.0.1\"\nconnectQr: \"WIFI:T:nopass;S:RooK-1A2B;P:;;\"\n",
			"connectTitle: \"HOTSPOT CONNECT\"\nconnectWordJoin: \"JOIN WI-FI\"\nconnectWordBrowse: \"THEN BROWSE TO\"\nconnectWordScan: \"scan to join Wi-Fi\"\n",
			"connectTitle: \"HOTSPOT CONNECT\"\nconnectWordJoin: \"JOIN WI-FI\"\nconnectWordBrowse: \"THEN BROWSE TO\"\nconnectWordScan: \"scan me\"\n"},
		{"connect wifi", "os:connect", "connectMode: \"wifi\"\nconnectSsid: \"home\"\nconnectUrl: \"http://rook.local\"\nconnectUrlAlt: \"http://10.0.0.9\"\n",
			"connectTitle: \"CONNECT\"\nconnectWordOnWifi: \"ON WI-FI\"\nconnectWordBrowse: \"THEN BROWSE TO\"\nconnectWordOr: \"or\"\n",
			"connectTitle: \"CONNECT\"\nconnectWordOnWifi: \"ON WI-FI\"\nconnectWordBrowse: \"THEN BROWSE TO\"\nconnectWordOr: \"else\"\n"},
		{"connect none", "os:connect", "connectMode: \"none\"\n",
			"connectTitle: \"CONNECT\"\nconnectWordNone: \"No network. Join a Wi-Fi under SYSTEM, WI-FI CONNECT.\"\n",
			"connectTitle: \"CONNECT\"\nconnectWordNone: \"No network.\"\n"},
		{"wifi list", "os:wifi", "connected: 1\nssid: \"home\"\nnetworks:\n  - ssid: \"home\"\n  - ssid: \"cafe\"\n    saved: 1\n    away: 1\n",
			"wifiAwayText: \"not in range\"\nwifiConnectedText: \"connected\"\n",
			"wifiAwayText: \"away\"\nwifiConnectedText: \"joined\"\n"},
		{"wifi empty", "os:wifi", "", "emptyText: \"(empty)\"\n", "emptyText: \"no networks\"\n"},
		{"wifi title", "os:wifi", "", "panelTitle: \"WI-FI\"\n", "panelTitle: \"WIFI\"\n"},
		{"nest title", "os:nest", "", "panelTitle: \"NEST\"\n", "panelTitle: \"NESTS\"\n"},
		{"extras title", "os:extras", "extras:\n  - name: \"Exit to shell\"\n", "panelTitle: \"EXTRAS\"\n", "panelTitle: \"MORE\"\n"},
		{"nest marks", "os:nest", "nests:\n  - name: \"home\"\n    current: 1\n  - name: \"att\"\n    saved: 1\n    away: 1\n",
			"nestAwayText: \"not found\"\nnestConnectedText: \"connected\"\n", "nestAwayText: \"gone\"\nnestConnectedText: \"on\"\n"},
		{"wifi disconnect", "os:wifi", "hotspotSsid: \"RooK-1A2B\"\ndisconnectSsid: \"home\"\ndisconnectCursor: 1\n",
			"disconnectTitle: \"WI-FI\"\ndisconnectTag: \"connected\"\ndisconnectLines:\n  - text: \"Disconnect? The RooK switches back\"\n  - text: \"to its own hotspot RooK-1A2B.\"\ndisconnectButtons:\n  - label: \"Disconnect\"\n  - label: \"Cancel\"\n",
			"disconnectTitle: \"WI-FI\"\ndisconnectTag: \"connected\"\ndisconnectLines:\n  - text: \"Disconnect?\"\ndisconnectButtons:\n  - label: \"Disconnect\"\n  - label: \"Cancel\"\n"},
		{"wifi known", "os:wifi", "knownSsid: \"cafe\"\nknownCursor: 0\n",
			"knownTitle: \"WI-FI\"\nknownTag: \"saved\"\nknownLines:\n  - text: \"The RooK knows this network.\"\nknownButtons:\n  - label: \"Connect\"\n  - label: \"Cancel\"\n  - label: \"Retype password\"\n",
			"knownTitle: \"WI-FI\"\nknownTag: \"saved\"\nknownLines:\n  - text: \"The RooK knows this network.\"\nknownButtons:\n  - label: \"Join\"\n  - label: \"Cancel\"\n  - label: \"Retype password\"\n"},
	} {
		old := pixHash(renderBG(t, systemFloor(tc.selected, tc.base), 800, 480))
		if got := pixHash(renderBG(t, systemFloor(tc.selected, tc.base+tc.same), 800, 480)); got != old {
			t.Errorf("%s: the producer's words, the same as the renderer's, draw other pixels", tc.name)
		}
		if got := pixHash(renderBG(t, systemFloor(tc.selected, tc.base+tc.other), 800, 480)); got == old {
			t.Errorf("%s: other words draw the same pixels: the field is not drawn", tc.name)
		}
	}
	if strings.Contains(systemFloor("os", ""), "systemLabel") {
		t.Fatal("the base block must not carry the words")
	}
}
