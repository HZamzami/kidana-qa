package domain

import (
	"math"
	"testing"

	"github.com/HZamzami/kidana-quality/internal/i18n"
)

func TestParseLatLng(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		lat, lng float64
		ok       bool
	}{
		{"decimal pair", "21.4133, 39.8933", 21.4133, 39.8933, true},
		{"space separated", "21.4133 39.8933", 21.4133, 39.8933, true},
		{"parentheses", "(21.4133,39.8933)", 21.4133, 39.8933, true},
		{"negative", "-33.8688, 151.2093", -33.8688, 151.2093, true},
		{"arabic digits and comma", "٢١٫٤١٣٣، ٣٩٫٨٩٣٣", 21.4133, 39.8933, true},
		{"rounds to 6 decimals", "21.41330049, 39.89330051", 21.4133, 39.893301, true},
		{"google place link prefers the place", "https://www.google.com/maps/place/X/@21.40,39.80,17z/data=!3m1!4b1!4m6!3m5!1s0x0:0x0!8m2!3d21.4133!4d39.8933", 21.4133, 39.8933, true},
		{"google view link", "https://www.google.com/maps/@21.4133,39.8933,18z", 21.4133, 39.8933, true},
		{"google search link", "https://www.google.com/maps/search/?api=1&query=21.4133,39.8933", 21.4133, 39.8933, true},
		{"google q link encoded", "https://maps.google.com/?q=21.4133%2C39.8933", 21.4133, 39.8933, true},
		{"osm marker link", "https://www.openstreetmap.org/?mlat=21.4133&mlon=39.8933#map=18/21.4133/39.8933", 21.4133, 39.8933, true},
		{"osm hash link", "https://www.openstreetmap.org/#map=17/21.4133/39.8933", 21.4133, 39.8933, true},
		{"dms as google shows it", `21°24'47.9"N 39°53'35.9"E`, 21.413306, 39.893306, true},
		{"dms south west", `33°52'7.7"S 151°12'33.5"W`, -33.868806, -151.209306, true},
		{"degrees with hemisphere", "21.4133° N, 39.8933° E", 21.4133, 39.8933, true},
		{"latitude out of range", "91, 39", 0, 0, false},
		{"longitude out of range", "21, 181", 0, 0, false},
		{"single number", "21.4133", 0, 0, false},
		{"garbage", "منى، مخيم 12", 0, 0, false},
		{"empty", "  ", 0, 0, false},
		{"bad minutes", `21°64'0"N 39°0'0"E`, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lat, lng, ok := ParseLatLng(tt.in)
			if ok != tt.ok || math.Abs(lat-tt.lat) > 1e-6 || math.Abs(lng-tt.lng) > 1e-6 {
				t.Fatalf("ParseLatLng(%q) = %v, %v, %v; want %v, %v, %v", tt.in, lat, lng, ok, tt.lat, tt.lng, tt.ok)
			}
		})
	}
}

func TestParsePin(t *testing.T) {
	tests := []struct {
		name, lat, lng string
		want           *Pin
		field, err     string
	}{
		{"both empty is no pin", "", "", nil, "", ""},
		{"valid pair", "21.4133", "39.8933", &Pin{21.4133, 39.8933}, "", ""},
		{"arabic digits", "٢١٫٤١٣٣", "٣٩٫٨٩٣٣", &Pin{21.4133, 39.8933}, "", ""},
		{"pair pasted in latitude", "21.4133, 39.8933", "", &Pin{21.4133, 39.8933}, "", ""},
		{"google link pasted in latitude", "https://maps.google.com/?q=21.4133,39.8933", "", &Pin{21.4133, 39.8933}, "", ""},
		{"latitude only", "21.4133", "", nil, "lng", PinErrBoth},
		{"longitude only", "", "39.8933", nil, "lat", PinErrBoth},
		{"latitude out of range", "95", "39", nil, "lat", PinErrLat},
		{"longitude out of range", "21", "-190", nil, "lng", PinErrLng},
		{"not a number", "abc", "39", nil, "lat", PinErrLat},
		{"NaN refused", "NaN", "39", nil, "lat", PinErrLat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, field, err := ParsePin(tt.lat, tt.lng)
			if field != tt.field || err != tt.err {
				t.Fatalf("field, err = %q, %q; want %q, %q", field, err, tt.field, tt.err)
			}
			if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Fatalf("pin = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDistanceAndPresence(t *testing.T) {
	// Masjid al-Haram to Masjid an-Nabawi is about 339 km in a straight line.
	if d := DistanceM(Pin{21.4225, 39.8262}, Pin{24.4672, 39.6111}); math.Abs(d-339_000) > 3_000 {
		t.Fatalf("Makkah–Madinah = %.0f m", d)
	}
	if d := DistanceM(Pin{21.4133, 39.8933}, Pin{21.4133, 39.8933}); d != 0 {
		t.Fatalf("same point = %v", d)
	}
	// 0.001° of latitude is ~111 m.
	if d := DistanceM(Pin{21.4133, 39.8933}, Pin{21.4143, 39.8933}); math.Abs(d-111.2) > 1 {
		t.Fatalf("0.001° = %.1f m", d)
	}
	cases := []struct {
		d    float64
		acc  float32
		want bool
	}{
		{50, 10, true}, {200, 0, true}, {250, 60, true}, {250, 20, false}, {5000, 4000, false},
	}
	for _, c := range cases {
		if got := OnSite(c.d, c.acc); got != c.want {
			t.Fatalf("OnSite(%v, %v) = %v", c.d, c.acc, got)
		}
	}
	if got := FmtDistance(i18n.EN, 1234); got != "1.2 km" {
		t.Fatalf("FmtDistance = %q", got)
	}
	if got := FmtDistance(i18n.EN, 35.4); got != "35 m" {
		t.Fatalf("FmtDistance = %q", got)
	}
}

func TestPinLinks(t *testing.T) {
	p := Pin{21.4133, 39.8933}
	if got := p.String(); got != "21.413300, 39.893300" {
		t.Fatalf("String = %q", got)
	}
	if got := p.GoogleMapsURL(); got != "https://www.google.com/maps/search/?api=1&query=21.413300,39.893300" {
		t.Fatalf("GoogleMapsURL = %q", got)
	}
	lat, lng := p.Ptrs()
	if back := PinOf(lat, lng); back == nil || *back != p {
		t.Fatalf("PinOf(Ptrs) = %v", back)
	}
	if PinOf(nil, lng) != nil {
		t.Fatal("half a pin must be nil")
	}
}
