package domain

import (
	"testing"

	"github.com/HZamzami/kidana-quality/internal/i18n"
)

func TestPinLinks(t *testing.T) {
	p := Pin{21.4133, 39.8933}
	if got := p.String(); got != "21.413300, 39.893300" {
		t.Fatalf("String = %q", got)
	}
	if got := p.GoogleMapsURL(); got != "https://www.google.com/maps/search/?api=1&query=21.413300,39.893300" {
		t.Fatalf("GoogleMapsURL = %q", got)
	}
	lat, lng := p.Lat, p.Lng
	if back := PinOf(&lat, &lng); back == nil || *back != p {
		t.Fatalf("PinOf = %v", back)
	}
	if PinOf(nil, &lng) != nil {
		t.Fatal("half a pair is no pin")
	}
}

func TestFmtDistance(t *testing.T) {
	if got := FmtDistance(i18n.EN, 1234); got != "1.2 km" {
		t.Fatalf("FmtDistance = %q", got)
	}
	if got := FmtDistance(i18n.EN, 35.4); got != "35 m" {
		t.Fatalf("FmtDistance = %q", got)
	}
}
