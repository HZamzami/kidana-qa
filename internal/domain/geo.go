package domain

import (
	"fmt"
	"math"
	"strconv"

	"github.com/HZamzami/kidana-quality/internal/i18n"
)

// A location is WGS84 latitude/longitude in decimal degrees (what GPS,
// Google Maps and OpenStreetMap use). Only GPS fixes are stored: where the
// inspector was, on inspections, photos and signatures. Nothing is typed in.

// Pin is a point on the map.
type Pin struct{ Lat, Lng float64 }

// PinOf returns the pin for a nullable pair, or nil when it isn't set.
func PinOf(lat, lng *float64) *Pin {
	if lat == nil || lng == nil {
		return nil
	}
	return &Pin{*lat, *lng}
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

// FmtDistance is a short distance for people: "35 م" / "1.2 كم" (GPS accuracy).
func FmtDistance(lang i18n.Lang, m float64) string {
	if m < 1000 {
		return strconv.Itoa(int(math.Round(m))) + " " + i18n.T(lang, "م")
	}
	return strconv.FormatFloat(math.Round(m/100)/10, 'f', -1, 64) + " " + i18n.T(lang, "كم")
}
