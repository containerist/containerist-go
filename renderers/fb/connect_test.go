package fb

import (
	"image/color"
	"os"
	"strings"
	"testing"
)

const connectBase = "CTN: screen-systems\nselected: \"os:connect\"\nname: \"games\"\nfocus: \"right\"\npanelIndex: 0\nstatus:\n  - label: \"Wi-Fi:\"\n    value: \"not connected\"\n"

const (
	hotspotFields = "connectSsid: \"RooK-1A2B\"\nconnectUrl: \"http://10.42.0.1\"\nconnectQr: \"WIFI:T:nopass;S:RooK-1A2B;;\"\n"
	wifiFields    = "connectMode: \"wifi\"\nconnectSsid: \"Konsandria\"\nconnectUrl: \"http://rione.local:8091\"\nconnectUrlAlt: \"http://192.168.178.135:8091\"\nconnectQr: \"\"\n"
	noneFields    = "connectMode: \"none\"\nconnectSsid: \"\"\nconnectUrl: \"\"\nconnectUrlAlt: \"\"\nconnectQr: \"\"\n"
)

var connectSizes = [][2]int{{480, 320}, {800, 480}}

// The hotspot case is what it was before connectMode: the golden was taken
// from the renderer without it, and the field changes nothing.
func TestConnectHotspotUnchanged(t *testing.T) {
	const path = "testdata/connect-hotspot.sha256"
	got := pixHash(renderBG(t, connectBase+hotspotFields+"---\n", 800, 480))
	if *update {
		os.WriteFile(path, []byte(got+"\n"), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden: %v", err)
	}
	if got != strings.TrimSpace(string(want)) {
		t.Fatal("the hotspot connect panel changed")
	}
	for _, sz := range connectSizes {
		old := pixHash(renderBG(t, connectBase+hotspotFields+"---\n", sz[0], sz[1]))
		with := pixHash(renderBG(t, connectBase+"connectMode: \"hotspot\"\nconnectUrlAlt: \"\"\n"+hotspotFields+"---\n", sz[0], sz[1]))
		if old != with {
			t.Fatalf("%dx%d: connectMode hotspot differs from no connectMode", sz[0], sz[1])
		}
	}
}

func TestConnectThreeCasesDiffer(t *testing.T) {
	for _, sz := range connectSizes {
		h := pixHash(renderBG(t, connectBase+hotspotFields+"---\n", sz[0], sz[1]))
		w := pixHash(renderBG(t, connectBase+wifiFields+"---\n", sz[0], sz[1]))
		n := pixHash(renderBG(t, connectBase+noneFields+"---\n", sz[0], sz[1]))
		if h == w || h == n || w == n {
			t.Fatalf("%dx%d: hotspot/wifi/none must differ", sz[0], sz[1])
		}
	}
}

// The title is "CONNECT" in the wifi and none cases (the hotspot's own
// "HOTSPOT CONNECT" stays): the title band of wifi and none matches, the
// hotspot's differs.
func TestConnectTitle(t *testing.T) {
	band := func(f string) [][]color.RGBA {
		img := renderBG(t, connectBase+f+"---\n", 800, 480)
		var rows [][]color.RGBA
		for y := 30; y < 50; y++ {
			var row []color.RGBA
			for x := 244; x < 788; x++ {
				row = append(row, img.RGBAAt(x, y))
			}
			rows = append(rows, row)
		}
		return rows
	}
	same := func(a, b [][]color.RGBA) bool {
		for y := range a {
			for x := range a[y] {
				if a[y][x] != b[y][x] {
					return false
				}
			}
		}
		return true
	}
	h, w, n := band(hotspotFields), band(wifiFields), band(noneFields)
	if !same(w, n) {
		t.Error("wifi and none must share the title CONNECT")
	}
	if same(h, w) {
		t.Error("the hotspot title (HOTSPOT CONNECT) must differ from CONNECT")
	}
}

func TestConnectWifiHasNoQR(t *testing.T) {
	white := color.RGBA{0xff, 0xff, 0xff, 0xff}
	for _, sz := range connectSizes {
		with := renderBG(t, connectBase+hotspotFields+"---\n", sz[0], sz[1])
		if countIn(with, white, 244, 40, sz[0], sz[1]) < 200 {
			t.Fatalf("%dx%d: hotspot case should draw a QR", sz[0], sz[1])
		}
		for _, f := range []string{wifiFields, noneFields} {
			img := renderBG(t, connectBase+f+"---\n", sz[0], sz[1])
			if n := countIn(img, white, 244, 40, sz[0], sz[1]); n != 0 {
				t.Fatalf("%dx%d: %d white pixels (a QR) with no hotspot", sz[0], sz[1], n)
			}
		}
	}
}

// Labels muted, SSID foreground, URL accent, the alt URL muted.
func TestConnectWifiColours(t *testing.T) {
	r := New()
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	img := renderBG(t, connectBase+wifiFields+"---\n", 800, 480)
	for name, c := range map[string]color.Color{"foreground": r.Foreground, "accent": r.Accent, "muted": muted} {
		if n := countIn(img, c, 244, 50, 790, 300); n < 30 {
			t.Errorf("%s: only %d pixels in the wifi panel", name, n)
		}
	}
	// the alt URL line is muted: more muted pixels with it than without
	noAlt := renderBG(t, connectBase+strings.Replace(wifiFields, "connectUrlAlt: \"http://192.168.178.135:8091\"", "connectUrlAlt: \"\"", 1)+"---\n", 800, 480)
	if countIn(img, muted, 244, 50, 790, 300) <= countIn(noAlt, muted, 244, 50, 790, 300) {
		t.Error("the alt URL is not drawn muted")
	}
}

// A long SSID or URL is clipped in the middle (never past the panel): two
// values that differ only in the clipped middle draw the same, and nothing
// reaches the right margin.
func TestConnectLongValuesClipped(t *testing.T) {
	long := strings.Repeat("A", 60) + "MID" + strings.Repeat("Z", 60)
	long2 := strings.Repeat("A", 60) + "xyz" + strings.Repeat("Z", 60)
	mk := func(ssid string) string {
		return connectBase + "connectMode: \"wifi\"\nconnectSsid: \"" + ssid + "\"\nconnectUrl: \"http://" + ssid + ".local:8091\"\nconnectUrlAlt: \"http://" + ssid + "\"\nconnectQr: \"\"\n---\n"
	}
	for _, sz := range connectSizes {
		a := renderBG(t, mk(long), sz[0], sz[1])
		b := renderBG(t, mk(long2), sz[0], sz[1])
		if pixHash(a) != pixHash(b) {
			t.Fatalf("%dx%d: the middle of a long value is drawn (not clipped)", sz[0], sz[1])
		}
		blank := renderBG(t, connectBase+noneFields+"---\n", sz[0], sz[1])
		for y := 0; y < sz[1]; y++ {
			for x := sz[0] - 11; x < sz[0]; x++ {
				if a.RGBAAt(x, y) != blank.RGBAAt(x, y) {
					t.Fatalf("%dx%d: text in the right margin at %d,%d", sz[0], sz[1], x, y)
				}
			}
		}
	}
}
