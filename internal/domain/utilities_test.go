package domain

import (
	"testing"
	"time"
)

func TestUtilityBlocks(t *testing.T) {
	d := func(s string) *time.Time { x, _ := time.Parse(time.DateOnly, s); return &x }
	mina, muzdalifah := int64(1), int64(3)
	rules := []UtilityRule{
		{Utility: UtilityPower, Provider: "الكهرباء", From: d("2027-05-08")},
		{Utility: UtilityWater, WaterPoint: "mist", Provider: "فقيه", From: d("2027-05-10")},
		{Utility: UtilityWater, SiteID: &mina, WaterPoint: "drinking", Provider: "الأمير متعب", From: d("2027-05-05")},
		{Utility: UtilityWater, SiteID: &muzdalifah, WaterPoint: "coolers", Provider: "شركة المياه الوطنية"},
		{Utility: UtilityWater, Provider: "شركة المياه الوطنية", From: d("2027-05-03")},
	}
	day := *d("2027-05-04")
	cases := []struct {
		name    string
		need    UtilityNeed
		site    int64
		block   string // provider of the one block, "" for none
		warning bool
	}{
		{"power before its date", UtilityNeed{Power: true}, mina, "الكهرباء", false},
		{"mist: general point row", UtilityNeed{Water: true, WaterPoint: "mist"}, mina, "فقيه", false},
		{"drinking at Mina: site + point wins", UtilityNeed{Water: true, WaterPoint: "drinking"}, mina, "الأمير متعب", false},
		{"drinking elsewhere: general row, available", UtilityNeed{Water: true, WaterPoint: "drinking"}, 2, "", false},
		{"coolers at Muzdalifah: no date yet", UtilityNeed{Water: true, WaterPoint: "coolers"}, muzdalifah, "", true},
		{"no needs", UtilityNeed{}, mina, "", false},
	}
	for _, c := range cases {
		b, w := UtilityBlocks(c.need, c.site, day, rules)
		got := ""
		if len(b) == 1 {
			got = b[0].Provider
		}
		if got != c.block || (len(w) > 0) != c.warning || len(b) > 1 {
			t.Errorf("%s: blocks %+v warnings %+v", c.name, b, w)
		}
	}
	// The day the service arrives, it no longer blocks.
	if b, _ := UtilityBlocks(UtilityNeed{Power: true}, mina, *d("2027-05-08"), rules); len(b) != 0 {
		t.Error("available from its date")
	}
	if s := ServicesOn(mina, day, rules); s != "water" {
		t.Errorf("services on %v: %q", day, s)
	}
	if s := ServicesOn(mina, *d("2027-06-01"), rules); s != "both" {
		t.Errorf("services later: %q", s)
	}
	if s := ServicesOn(mina, day, nil); s != "" {
		t.Errorf("nothing known: %q", s)
	}
}
