package excel

import (
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/i18n"
)

// DrillExport is one فرضية in the export.
type DrillExport struct {
	Ref, Status, Scenario, TargetSystem, Site, Location, System, Contractor, Evaluator string
	TicketNo, AssetCode, Parties, Services, Note                                       string
	Repeat                                                                             int
	Day                                                                                time.Time
	Reported                                                                           *time.Time
	Response, Repair, Total                                                            *time.Duration
	NoShow                                                                             bool
	Score                                                                              *float64
	Passed                                                                             *bool
	Results                                                                            []DrillResultExport
}

// DrillResultExport is one criterion's result.
type DrillResultExport struct {
	Pos                                   int
	Label, Expected, Result, Reason, Note string
	Weight                                float64 // -1 when retired or gone
}

// DrillsWorkbook exports فرضيات in two sheets: one row per فرضية, and one row
// per criterion result (long format, so columns never shift whatever the
// scenario).
func DrillsWorkbook(l i18n.Lang, items []DrillExport) (*excelize.File, error) {
	f := excelize.NewFile()
	st, err := newStyles(f)
	if err != nil {
		return nil, err
	}
	rtl := l != i18n.EN
	lbl := func(m map[string]string, k string) string {
		if k == "" {
			return ""
		}
		return i18n.T(l, domain.Label(m, k))
	}
	mins := func(d *time.Duration) any {
		if d == nil {
			return ""
		}
		return int(d.Minutes())
	}

	sh := i18n.T(l, "الفرضيات")
	if _, err := f.NewSheet(sh); err != nil {
		return nil, err
	}
	_ = f.SetSheetView(sh, 0, &excelize.ViewOptions{RightToLeft: &rtl})
	headers := []string{i18n.T(l, "الفرضية"), i18n.T(l, "التاريخ"), i18n.T(l, "التاريخ (هجري)"), i18n.T(l, "الحالة"),
		i18n.T(l, "السيناريو"), i18n.T(l, "النظام المستهدف"), i18n.T(l, "التكرار"), i18n.T(l, "الموقع"), i18n.T(l, "المكان"),
		i18n.T(l, "المنظومة"), i18n.T(l, "المقاول"), i18n.T(l, "المقيّم"), i18n.T(l, "رقم البلاغ"), i18n.T(l, "رقم اللاصق"),
		i18n.T(l, "وقت الإبلاغ"), i18n.T(l, "زمن الاستجابة (دقيقة)"), i18n.T(l, "زمن المعالجة (دقيقة)"), i18n.T(l, "الزمن الكلي (دقيقة)"),
		i18n.T(l, "لم يحضر المقاول"), i18n.T(l, "النسبة"), i18n.T(l, "النتيجة"), i18n.T(l, "الجهات المشاركة"),
		i18n.T(l, "الخدمات المتوفرة"), i18n.T(l, "ملاحظات")}
	setRow(f, sh, 1, toAny(headers), st.head)
	_ = f.SetColWidth(sh, "A", "X", 14)
	_ = f.SetColWidth(sh, "E", "E", 30)
	_ = f.SetColWidth(sh, "V", "V", 30)
	_ = f.SetColWidth(sh, "X", "X", 40)
	for i, it := range items {
		var score, result any = "", ""
		resStyle := st.text
		if it.Score != nil {
			score = *it.Score
		}
		if it.Passed != nil {
			result = i18n.T(l, "لم تجتز")
			resStyle = st.fail
			if *it.Passed {
				result, resStyle = i18n.T(l, "اجتازت"), st.pass
			}
		}
		var reported any = ""
		if it.Reported != nil {
			reported = it.Reported.In(dates.Riyadh).Format("15:04")
		}
		noShow := ""
		if it.NoShow {
			noShow = i18n.T(l, "نعم")
		}
		vals := []any{it.Ref, dayOf(it.Day), dates.HijriIn(l, it.Day), lbl(domain.DrillStatusLabels, it.Status), it.Scenario,
			it.TargetSystem, it.Repeat, it.Site, it.Location, it.System, it.Contractor, it.Evaluator, it.TicketNo, it.AssetCode,
			reported, mins(it.Response), mins(it.Repair), mins(it.Total), noShow, score, result, it.Parties,
			lbl(domain.DrillServiceLabels, it.Services), it.Note}
		for ci, v := range vals {
			a := axis(ci+1, i+2)
			_ = f.SetCellValue(sh, a, v)
			style := st.text
			switch ci {
			case 1:
				style = st.date
			case 6, 15, 16, 17, 19:
				style = st.num
			case 20:
				style = resStyle
			case 23:
				style = st.wrap
			}
			_ = f.SetCellStyle(sh, a, a, style)
		}
	}
	if err := f.AutoFilter(sh, "A1:"+axis(len(headers), max(len(items)+1, 2)), nil); err != nil {
		return nil, err
	}

	sh2 := i18n.T(l, "المعايير")
	if _, err := f.NewSheet(sh2); err != nil {
		return nil, err
	}
	_ = f.SetSheetView(sh2, 0, &excelize.ViewOptions{RightToLeft: &rtl})
	h2 := []string{i18n.T(l, "الفرضية"), i18n.T(l, "التاريخ"), i18n.T(l, "السيناريو"), i18n.T(l, "الموقع"), i18n.T(l, "المقاول"),
		"#", i18n.T(l, "المعيار"), i18n.T(l, "النتيجة المتوقعة"), i18n.T(l, "النتيجة"), i18n.T(l, "السبب"), i18n.T(l, "ملاحظة"), i18n.T(l, "الوزن %")}
	setRow(f, sh2, 1, toAny(h2), st.head)
	_ = f.SetColWidth(sh2, "A", "L", 14)
	_ = f.SetColWidth(sh2, "C", "C", 26)
	_ = f.SetColWidth(sh2, "F", "F", 5)
	_ = f.SetColWidth(sh2, "G", "H", 40)
	_ = f.SetColWidth(sh2, "K", "K", 30)
	row := 2
	for _, it := range items {
		for _, rs := range it.Results {
			style := st.text
			switch rs.Result {
			case domain.DrillPass:
				style = st.pass
			case domain.DrillFail:
				style = st.fail
			}
			vals := []any{it.Ref, dayOf(it.Day), it.Scenario, it.Site, it.Contractor, rs.Pos, rs.Label, rs.Expected,
				lbl(domain.DrillResultLabels, rs.Result), lbl(domain.DrillReasonLabels, rs.Reason), rs.Note, weightCell(rs.Weight)}
			for ci, v := range vals {
				a := axis(ci+1, row)
				_ = f.SetCellValue(sh2, a, v)
				s := st.text
				switch ci {
				case 1:
					s = st.date
				case 5:
					s = st.num
				case 6, 7, 10:
					s = st.wrap
				case 11:
					s = st.num
				case 8:
					s = style
				}
				_ = f.SetCellStyle(sh2, a, a, s)
			}
			row++
		}
	}
	if err := f.AutoFilter(sh2, "A1:"+axis(len(h2), max(row-1, 2)), nil); err != nil {
		return nil, err
	}
	if err := f.DeleteSheet("Sheet1"); err != nil {
		return nil, err
	}
	f.SetActiveSheet(0)
	return f, nil
}

func weightCell(w float64) any {
	if w < 0 {
		return ""
	}
	return w
}
