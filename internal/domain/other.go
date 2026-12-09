package domain

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// OtherKey is the value of every «أخرى» choice. Picking it asks for a short
// text saying what the other thing is.
const OtherKey = "other"

// MaxOtherLen caps the text typed for «أخرى».
const MaxOtherLen = 120

// OtherText returns the text to store next to a single choice: empty unless
// «أخرى» is chosen. ok is false when «أخرى» is chosen and the text is empty
// or too long.
func OtherText(choice, text string) (string, bool) {
	if choice != OtherKey {
		return "", true
	}
	return checkOther(text)
}

// OtherTextIn is OtherText for a multiple choice.
func OtherTextIn(choices []string, text string) (string, bool) {
	if !slices.Contains(choices, OtherKey) {
		return "", true
	}
	return checkOther(text)
}

func checkOther(text string) (string, bool) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || utf8.RuneCountInString(text) > MaxOtherLen {
		return text, false
	}
	return text, true
}

// WithOther is a choice's label, with the typed text in place of «أخرى».
func WithOther(label, choice, text string) string {
	if choice == OtherKey && text != "" {
		return text
	}
	return label
}

var phoneRe = regexp.MustCompile(`^(?:\+?966|0)?5\d{8}$|^01[1-7]\d{7}$`)

// NormPhone cleans a phone number typed with Arabic digits, spaces or dashes.
// ok is false for anything that is not a Saudi mobile (05…, +9665…) or a
// landline (01…). An empty number is fine: phones are optional.
func NormPhone(v string) (string, bool) {
	v = ASCIIDigits(v)
	v = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", "\u200e", "", "\u200f", "").Replace(v)
	if v == "" {
		return "", true
	}
	if strings.HasPrefix(v, "00") {
		v = "+" + v[2:]
	}
	if !phoneRe.MatchString(v) {
		return v, false
	}
	return v, true
}

// Person is a name with an optional phone number (witnesses).
type Person struct {
	Name  string
	Phone string
}

// MaxPeople caps a list of witnesses.
const MaxPeople = 20

// CleanPeople pairs the names and phones of a repeat-row list, drops rows
// left empty, and reports the first row whose phone is invalid or that has
// a phone and no name (1-based; 0 when all are fine).
func CleanPeople(names, phones []string) ([]Person, int) {
	var out []Person
	bad := 0
	for i := range max(len(names), len(phones)) {
		var n, p string
		if i < len(names) {
			n = strings.Join(strings.Fields(names[i]), " ")
		}
		if i < len(phones) {
			p = phones[i]
		}
		if n == "" && strings.TrimSpace(p) == "" {
			continue
		}
		ph, ok := NormPhone(p)
		if (!ok || n == "" || utf8.RuneCountInString(n) > 120) && bad == 0 {
			bad = len(out) + 1
		}
		out = append(out, Person{Name: n, Phone: ph})
	}
	if len(out) > MaxPeople && bad == 0 {
		bad = MaxPeople + 1
	}
	return out, bad
}
