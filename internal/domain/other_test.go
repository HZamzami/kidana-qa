package domain

import (
	"strings"
	"testing"
)

func TestOtherText(t *testing.T) {
	cases := []struct {
		choice, text, want string
		ok                 bool
	}{
		{"slip", "ignored", "", true},
		{"other", "  سقوط   سقالة ", "سقوط سقالة", true},
		{"other", "  ", "", false},
		{"other", strings.Repeat("أ", 121), strings.Repeat("أ", 121), false},
	}
	for _, c := range cases {
		got, ok := OtherText(c.choice, c.text)
		if got != c.want || ok != c.ok {
			t.Errorf("OtherText(%q,%q) = %q,%v want %q,%v", c.choice, c.text, got, ok, c.want, c.ok)
		}
	}
	if _, ok := OtherTextIn([]string{"a", "other"}, ""); ok {
		t.Error("multi other without text should fail")
	}
	if got, ok := OtherTextIn([]string{"a"}, "x"); got != "" || !ok {
		t.Error("multi without other should clear the text")
	}
	if WithOther("أخرى", "other", "رافعة") != "رافعة" || WithOther("انزلاق", "slip", "") != "انزلاق" {
		t.Error("WithOther")
	}
}

func TestNormPhone(t *testing.T) {
	good := map[string]string{
		"0551234567": "0551234567", "٠٥٥١٢٣٤٥٦٧": "0551234567", "055 123 4567": "0551234567",
		"+966551234567": "+966551234567", "00966551234567": "+966551234567", "0125551234": "0125551234", "": "",
	}
	for in, want := range good {
		if got, ok := NormPhone(in); !ok || got != want {
			t.Errorf("NormPhone(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"12345", "0451234567", "abc", "05512345678"} {
		if _, ok := NormPhone(in); ok {
			t.Errorf("NormPhone(%q) should fail", in)
		}
	}
}

func TestCleanPeople(t *testing.T) {
	ps, bad := CleanPeople([]string{"أحمد", "", " سالم ", ""}, []string{"0551234567", "", "", "0551234567"})
	if bad != 3 || len(ps) != 3 || ps[1].Name != "سالم" {
		t.Fatalf("got %v bad=%d", ps, bad)
	}
	ps, bad = CleanPeople([]string{"أحمد", "خالد"}, []string{"123", ""})
	if bad != 1 || len(ps) != 2 {
		t.Fatalf("bad phone: %v %d", ps, bad)
	}
	if ps, bad = CleanPeople(nil, nil); len(ps) != 0 || bad != 0 {
		t.Fatal("empty")
	}
}
