package excel

import (
	"io"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/i18n"
)

// The drill sheet (خطط الفرضيات): the old system's 16 columns, one row per
// خطة. Titles are matched loosely, in Arabic or English.

// planColumns are the template's columns in order; the parser finds each by
// title, so a sheet with the columns in another order still reads.
var planColumns = []struct {
	Title    string
	Width    float64
	Required bool
}{
	{"رقم الفرضية", 10, true},
	{"نوع الفرضية", 16, false},
	{"القطاع المالك", 14, false},
	{"الإدارة المالكة", 14, false},
	{"القسم/المنظومة", 16, false},
	{"الموقع", 18, false},
	{"النظام المستهدف", 16, false},
	{"المقاول المنفذ", 18, false},
	{"الاستشاري", 14, false},
	{"نوع العطل", 24, true},
	{"وصف السيناريو", 40, false},
	{"طريقة اختبار الإجراءات", 50, false},
	{"طريقة اختبار معايير القياس", 50, false},
	{"النتيجة المتوقعة", 50, false},
	{"خطة التخفيف", 40, false},
	{"عدد الفرضيات المستهدفة", 12, false},
}

// SheetDrillPlans is the plans sheet's name.
const SheetDrillPlans = "خطط الفرضيات"

// DrillPlanRow is one row of the drill sheet.
type DrillPlanRow struct {
	Row, No, Target                                                      int
	DrillType, Sector, Department, System, Site, Location, TargetSystem  string
	Contractor, Consultant, Scenario, Description, Method, MeasureMethod string
	Expected, Mitigation                                                 string
}

// DrillPlanResult is a parsed drill sheet.
type DrillPlanResult struct {
	Rows     []DrillPlanRow
	Skipped  int
	Warnings []string
	Lang     i18n.Lang
}

func (r *DrillPlanResult) warn(format string, args ...any) {
	if len(r.Warnings) < 300 {
		r.Warnings = append(r.Warnings, i18n.Tf(r.Lang, format, args...))
	}
}

// maxPlanRows caps one import.
const maxPlanRows = 3000

// ParseDrillPlans reads the drill sheet: the first sheet whose header row
// (within the first 10 rows) has «رقم الفرضية» and «نوع العطل».
func ParseDrillPlans(r io.Reader, l i18n.Lang) (*DrillPlanResult, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	for _, name := range f.GetSheetList() {
		rows, err := f.GetRows(name, excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, err
		}
		for hr := 0; hr < len(rows) && hr < 10; hr++ {
			h := newHeader(rows[hr])
			if h.find("رقم الفرضية") >= 0 && h.find("نوع العطل") >= 0 {
				res := &DrillPlanResult{Lang: l}
				parseDrillPlans(res, h, rows[hr+1:], hr+2)
				return res, nil
			}
		}
	}
	return nil, ErrUnrecognised
}

func parseDrillPlans(res *DrillPlanResult, h header, rows [][]string, firstRow int) {
	col := func(names ...string) int { return h.find(names...) }
	c := map[string]int{
		"no": col("رقم الفرضية"), "type": col("نوع الفرضية"), "sector": col("القطاع المالك"), "dept": col("الإدارة المالكة"),
		"system": col("القسم/المنظومة", "المنظومة", "القسم"), "site": col("الموقع"), "target_system": col("النظام المستهدف"),
		"contractor": col("المقاول المنفذ", "المقاول منفذة", "المقاول"), "consultant": col("الاستشاري"), "scenario": col("نوع العطل"),
		"desc": col("وصف السيناريو"), "method": col("طريقة اختبار الإجراءات"), "measure": col("طريقة اختبار معايير القياس"),
		"expected": col("النتيجة المتوقعة"), "mitigation": col("خطة التخفيف"), "target": col("عدد الفرضيات المستهدفة", "العدد المستهدف"),
	}
	seen := map[int]bool{}
	for i, row := range rows {
		rn := firstRow + i
		if emptyRow(row) {
			continue
		}
		if len(res.Rows) >= maxPlanRows {
			res.warn("توقف الاستيراد عند %d صف.", maxPlanRows)
			res.Skipped += len(rows) - i
			return
		}
		get := func(k string) string { return cell(row, c[k]) }
		multi := func(k string) string { // keep the line breaks of long texts
			if c[k] < 0 || c[k] >= len(row) {
				return ""
			}
			return strings.TrimSpace(strings.ReplaceAll(row[c[k]], "\r", ""))
		}
		no, err := strconv.Atoi(domain.ASCIIDigits(strings.TrimSuffix(get("no"), ".0")))
		if err != nil || no < 1 {
			res.warn("الصف %d: رقم الفرضية «%s» غير صالح — تم تجاهله.", rn, get("no"))
			res.Skipped++
			continue
		}
		if seen[no] {
			res.warn("الصف %d: رقم الفرضية %d مكرر في الملف — تم تجاهله.", rn, no)
			res.Skipped++
			continue
		}
		scenario := strings.Join(strings.Fields(get("scenario")), " ")
		if scenario == "" {
			res.warn("الصف %d: نوع العطل فارغ — تم تجاهله.", rn)
			res.Skipped++
			continue
		}
		target := 1
		if t := domain.ASCIIDigits(strings.TrimSuffix(get("target"), ".0")); t != "" {
			n, err := strconv.Atoi(t)
			if err != nil || n < 0 || n > domain.MaxPlanTarget {
				res.warn("الصف %d: العدد المستهدف «%s» غير صالح — اعتُبر 1.", rn, get("target"))
			} else {
				target = n
			}
		}
		seen[no] = true
		site, location := domain.SplitSiteLocation(get("site"))
		res.Rows = append(res.Rows, DrillPlanRow{
			Row: rn, No: no, Target: target,
			DrillType: clip120(get("type")), Sector: clip120(get("sector")), Department: clip120(get("dept")),
			System: clip120(get("system")), Site: site, Location: clip120(location), TargetSystem: clipN(get("target_system"), 80),
			Contractor: clip120(get("contractor")), Consultant: clip120(get("consultant")), Scenario: clip120(scenario),
			Description: clipN(multi("desc"), 4000), Method: clipN(multi("method"), 4000), MeasureMethod: clipN(multi("measure"), 4000),
			Expected: clipN(multi("expected"), 8000), Mitigation: clipN(multi("mitigation"), 4000),
		})
	}
}

func clip120(s string) string { return clipN(strings.Join(strings.Fields(s), " "), 120) }

func clipN(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// DrillPlansTemplate is an empty drill sheet with one example row.
func DrillPlansTemplate(l i18n.Lang) (*excelize.File, error) {
	f := excelize.NewFile()
	st, err := newStyles(f)
	if err != nil {
		return nil, err
	}
	sh := i18n.T(l, SheetDrillPlans)
	if err := f.SetSheetName("Sheet1", sh); err != nil {
		return nil, err
	}
	rtl := l != i18n.EN
	_ = f.SetSheetView(sh, 0, &excelize.ViewOptions{RightToLeft: &rtl})
	for i, c := range planColumns {
		a := axis(i+1, 1)
		title := i18n.T(l, c.Title)
		if c.Required {
			title += " *"
		}
		_ = f.SetCellValue(sh, a, title)
		_ = f.SetCellStyle(sh, a, a, st.head)
		_ = f.SetColWidth(sh, axisCol(i+1), axisCol(i+1), c.Width)
	}
	_ = f.SetRowHeight(sh, 1, 34)
	_ = f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	example := []any{1, i18n.T(l, "فرضية تشغيلية"), i18n.T(l, "العمليات"), i18n.T(l, "المرافق"), i18n.T(l, "الخيام"),
		i18n.T(l, "منى - قسم أ"), i18n.T(l, "الكهرباء"), "", "", i18n.T(l, "انقطاع الكهرباء كلي"),
		i18n.T(l, "انقطاع كامل في التيار الكهربائي عن المخيم."),
		i18n.T(l, "الاختبار الأول: تأمين الموقع") + "\n" + i18n.T(l, "يؤمّن الفريق منطقة العمل ويبعد غير المختصين."),
		i18n.T(l, "الاختبار الأول: قياس زمن الاستجابة") + "\n" + i18n.T(l, "من استلام البلاغ حتى وصول الفريق."),
		"• " + i18n.T(l, "تأمين الموقع: تم تأمين موقع العمل ومنع المخاطر الكهربائية"),
		"• " + i18n.T(l, "تشغيل المولدات الاحتياطية لتغذية الأنظمة الحيوية."), 3}
	for i, v := range example {
		a := axis(i+1, 2)
		_ = f.SetCellValue(sh, a, v)
		_ = f.SetCellStyle(sh, a, a, st.wrap)
	}
	return f, nil
}
