package domain

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/HZamzami/kidana-quality/internal/i18n"
)

// A map pin is stored as WGS84 latitude/longitude in decimal degrees (what
// GPS, Google Maps and OpenStreetMap use), rounded to 6 decimals (~10 cm).

// Pin is a point on the map.
type Pin struct{ Lat, Lng float64 }

// PinOf returns the pin for a nullable pair, or nil when it isn't set.
func PinOf(lat, lng *float64) *Pin {
	if lat == nil || lng == nil {
		return nil
	}
	return &Pin{*lat, *lng}
}

// ValidLatLng reports whether a pair is on Earth.
func ValidLatLng(lat, lng float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lng) && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

var (
	reGoogle3d4d = regexp.MustCompile(`!3d(-?\d+(?:\.\d+)?)!4d(-?\d+(?:\.\d+)?)`)
	reQuery      = regexp.MustCompile(`[?&](?:q|query|ll|destination|center|mlat)=(-?\d+(?:\.\d+)?)(?:\s*(?:,|%2C|&mlon=)\s*)(-?\d+(?:\.\d+)?)`)
	reAt         = regexp.MustCompile(`@(-?\d+(?:\.\d+)?),(-?\d+(?:\.\d+)?)`)
	reOSMHash    = regexp.MustCompile(`#map=\d+/(-?\d+(?:\.\d+)?)/(-?\d+(?:\.\d+)?)`)
	rePlain      = regexp.MustCompile(`^\(?\s*(-?\d+(?:\.\d+)?)\s*°?\s*(?:,|;|\s)\s*(-?\d+(?:\.\d+)?)\s*°?\s*\)?$`)
	reDMS        = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*°\s*(?:(\d+(?:\.\d+)?)\s*['′’]\s*)?(?:(\d+(?:\.\d+)?)\s*(?:"|″|”|''|′′)\s*)?([NSEW])`)
	reHemi       = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*°?\s*([NS])\s*[,;\s]\s*(\d+(?:\.\d+)?)\s*°?\s*([EW])$`)
)

// normCoords normalises Arabic digits and separators.
func normCoords(s string) string {
	s = ASCIIDigits(s)
	s = strings.NewReplacer("\u066b", ".", "\u060c", ",", "\u2212", "-", "\u200f", "", "\u200e", "").Replace(s)
	return strings.TrimSpace(s)
}

// ParseLatLng reads a location as people paste it: "21.4133, 39.8933",
// a Google Maps or OpenStreetMap link, or degrees-minutes-seconds such as
// 21°24'47.9"N 39°53'35.9"E. Arabic digits and separators are accepted.
func ParseLatLng(s string) (lat, lng float64, ok bool) {
	s = normCoords(s)
	if s == "" {
		return 0, 0, false
	}
	pair := func(m []string) (float64, float64, bool) {
		a, err1 := strconv.ParseFloat(m[1], 64)
		b, err2 := strconv.ParseFloat(m[2], 64)
		if err1 != nil || err2 != nil || !ValidLatLng(a, b) {
			return 0, 0, false
		}
		return round6(a), round6(b), true
	}
	// In a Google Maps link the place itself (!3d!4d) beats the view centre (@).
	for _, re := range []*regexp.Regexp{reGoogle3d4d, reQuery, reAt, reOSMHash, rePlain} {
		if m := re.FindStringSubmatch(s); m != nil {
			return pair(m)
		}
	}
	upper := strings.ToUpper(s)
	if m := reHemi.FindStringSubmatch(upper); m != nil {
		a, _ := strconv.ParseFloat(m[1], 64)
		b, _ := strconv.ParseFloat(m[3], 64)
		if m[2] == "S" {
			a = -a
		}
		if m[4] == "W" {
			b = -b
		}
		if ValidLatLng(a, b) {
			return round6(a), round6(b), true
		}
		return 0, 0, false
	}
	if ms := reDMS.FindAllStringSubmatch(upper, -1); len(ms) == 2 {
		var la, lo *float64
		for _, m := range ms {
			deg, _ := strconv.ParseFloat(m[1], 64)
			mins, _ := strconv.ParseFloat(orZero(m[2]), 64)
			secs, _ := strconv.ParseFloat(orZero(m[3]), 64)
			if mins >= 60 || secs >= 60 {
				return 0, 0, false
			}
			v := deg + mins/60 + secs/3600
			switch m[4] {
			case "S", "W":
				v = -v
			}
			if m[4] == "N" || m[4] == "S" {
				la = &v
			} else {
				lo = &v
			}
		}
		if la != nil && lo != nil && ValidLatLng(*la, *lo) {
			return round6(*la), round6(*lo), true
		}
	}
	return 0, 0, false
}

func orZero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

// PinError keys (Arabic source strings, translated by the caller).
const (
	PinErrBoth  = "أدخل خط العرض وخط الطول معاً"
	PinErrLat   = "خط العرض غير صالح: من 90 جنوباً إلى 90 شمالاً"
	PinErrLng   = "خط الطول غير صالح: من 180 غرباً إلى 180 شرقاً"
	PinErrPaste = "تعذّر فهم الإحداثيات"
)

// ParsePin validates the latitude and longitude fields of a form. Both
// empty means no pin. A full pair pasted into the latitude field (with the
// longitude empty) is accepted too. It returns the field at fault and the
// error key when the input is invalid.
func ParsePin(latStr, lngStr string) (pin *Pin, field, errKey string) {
	latStr, lngStr = normCoords(latStr), normCoords(lngStr)
	switch {
	case latStr == "" && lngStr == "":
		return nil, "", ""
	case lngStr == "":
		if la, lo, ok := ParseLatLng(latStr); ok {
			return &Pin{la, lo}, "", ""
		}
		return nil, "lng", PinErrBoth
	case latStr == "":
		return nil, "lat", PinErrBoth
	}
	la, err := strconv.ParseFloat(latStr, 64)
	if err != nil || math.IsNaN(la) || la < -90 || la > 90 {
		return nil, "lat", PinErrLat
	}
	lo, err := strconv.ParseFloat(lngStr, 64)
	if err != nil || math.IsNaN(lo) || lo < -180 || lo > 180 {
		return nil, "lng", PinErrLng
	}
	return &Pin{round6(la), round6(lo)}, "", ""
}

// Ptrs returns the pin as the nullable pair the database stores.
func (p *Pin) Ptrs() (lat, lng *float64) {
	if p == nil {
		return nil, nil
	}
	a, b := p.Lat, p.Lng
	return &a, &b
}

// FmtCoord formats one coordinate with 6 decimals.
func FmtCoord(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }

// String is "lat, lng" as Google Maps accepts it.
func (p Pin) String() string { return FmtCoord(p.Lat) + ", " + FmtCoord(p.Lng) }

// GoogleMapsURL opens the pin in Google Maps (app or web).
func (p Pin) GoogleMapsURL() string {
	return fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%s,%s", FmtCoord(p.Lat), FmtCoord(p.Lng))
}

// OSMURL opens the pin on OpenStreetMap.
func (p Pin) OSMURL() string {
	la, lo := FmtCoord(p.Lat), FmtCoord(p.Lng)
	return fmt.Sprintf("https://www.openstreetmap.org/?mlat=%s&mlon=%s#map=18/%s/%s", la, lo, la, lo)
}

// DistanceM is the great-circle distance between two pins in metres.
func DistanceM(a, b Pin) float64 {
	const r = 6371008.8 // mean Earth radius
	rad := math.Pi / 180
	dLat := (b.Lat - a.Lat) * rad
	dLng := (b.Lng - a.Lng) * rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(a.Lat*rad)*math.Cos(b.Lat*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(h)))
}

// PresenceRadiusM is how far from the pinned location an inspector may be
// and still count as on site, before the GPS accuracy is added.
const PresenceRadiusM = 200

// OnSite reports whether a GPS fix (with its accuracy in metres) is close
// enough to the pinned location. Accuracy counts up to 500 m only, so a
// very poor fix can't make any distance look fine.
func OnSite(distanceM float64, accuracyM float32) bool {
	acc := math.Min(math.Max(float64(accuracyM), 0), 500)
	return distanceM <= PresenceRadiusM+acc
}

// FmtDistance is a short distance for people: "35 م" / "1.2 كم".
func FmtDistance(lang i18n.Lang, m float64) string {
	if m < 1000 {
		return strconv.Itoa(int(math.Round(m))) + " " + i18n.T(lang, "م")
	}
	return strconv.FormatFloat(math.Round(m/100)/10, 'f', -1, 64) + " " + i18n.T(lang, "كم")
}
