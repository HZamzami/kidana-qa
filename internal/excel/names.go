package excel

import (
	"io"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"github.com/HZamzami/kidana-quality/internal/i18n"
)

// A name list is the simplest workbook: the first sheet, the Arabic name in
// the first column and an optional English name in the second. A title row
// is recognised and skipped, so a list pasted with or without one works.

// NameRow is one name from a name list.
type NameRow struct {
	Row          int
	Name, NameEn string
}

// MaxNameLen is the longest list name accepted (as in the settings form).
const MaxNameLen = 120

// maxNames caps one import.
const maxNames = 2000

// ParseNames reads a name list. Blank rows and names repeated in the file
// are skipped; too-long names are reported in tooLong (row numbers).
func ParseNames(r io.Reader, titles ...string) (rows []NameRow, tooLong []int, err error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, nil, ErrUnrecognised
	}
	all, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, nil, err
	}
	isTitle := map[string]bool{}
	for _, t := range append(titles, "الاسم", "الاسم بالعربية", "الاسم بالإنجليزية") {
		isTitle[Norm(t)] = true
		isTitle[Norm(i18n.T(i18n.EN, t))] = true
	}
	seen := map[string]bool{}
	for i, row := range all {
		cell := func(c int) string {
			if c < len(row) {
				return strings.Join(strings.Fields(row[c]), " ")
			}
			return ""
		}
		name, en := cell(0), cell(1)
		if name == "" {
			continue
		}
		if i == 0 && isTitle[Norm(name)] {
			continue
		}
		if utf8.RuneCountInString(name) > MaxNameLen || utf8.RuneCountInString(en) > MaxNameLen {
			tooLong = append(tooLong, i+1)
			continue
		}
		if seen[Norm(name)] {
			continue
		}
		seen[Norm(name)] = true
		rows = append(rows, NameRow{Row: i + 1, Name: name, NameEn: en})
		if len(rows) == maxNames {
			break
		}
	}
	return rows, tooLong, nil
}

// NamesTemplate is an empty name list with its two column titles, to fill in.
func NamesTemplate(l i18n.Lang, title string) (*excelize.File, error) {
	f := excelize.NewFile()
	st, err := newStyles(f)
	if err != nil {
		return nil, err
	}
	sh := i18n.T(l, title)
	if err := f.SetSheetName("Sheet1", sh); err != nil {
		return nil, err
	}
	rtl := l != i18n.EN
	_ = f.SetSheetView(sh, 0, &excelize.ViewOptions{RightToLeft: &rtl})
	for i, h := range []string{i18n.T(l, "الاسم بالعربية") + " *", i18n.T(l, "الاسم بالإنجليزية")} {
		a := axis(i+1, 1)
		_ = f.SetCellValue(sh, a, h)
		_ = f.SetCellStyle(sh, a, a, st.head)
	}
	_ = f.SetColWidth(sh, "A", "B", 36)
	_ = f.SetRowHeight(sh, 1, 28)
	_ = f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	return f, nil
}
