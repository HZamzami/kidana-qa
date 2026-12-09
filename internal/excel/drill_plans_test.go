package excel

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/HZamzami/kidana-quality/internal/i18n"
)

func TestParseDrillPlans(t *testing.T) {
	// The template reads back as one plan.
	tf, err := DrillPlansTemplate(i18n.AR)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tf.Write(&buf); err != nil {
		t.Fatal(err)
	}
	res, err := ParseDrillPlans(&buf, i18n.AR)
	if err != nil || len(res.Rows) != 1 {
		t.Fatalf("template: %v %+v", err, res)
	}
	r := res.Rows[0]
	if r.No != 1 || r.Site != "منى" || r.Location != "قسم أ" || r.Scenario != "انقطاع الكهرباء كلي" || r.Target != 3 || r.System != "الخيام" {
		t.Fatalf("template row: %+v", r)
	}

	// Columns in another order, the old sheet's «المقاول منفذة», a title row
	// above the header, and bad rows.
	f := excelize.NewFile()
	rows := [][]any{
		{"نظام الفرضيات"},
		{"نوع العطل", "رقم الفرضية", "الموقع", "المقاول منفذة", "عدد الفرضيات المستهدفة", "النتيجة المتوقعة"},
		{"تسريب مياه", 7, "عرفات", "عزام الشريف", "٢", "• تأمين الموقع: تم\n• احتواء التسريب: تم"},
		{"تسريب مياه", 7, "عرفات", "", 1, ""},
		{"", 8, "منى", "", 1, ""},
		{"تعطل مصعد", "x", "منى", "", 1, ""},
		{"تعطل مصعد", 9, "منى - مبنى 3", "", "كثير", ""},
	}
	for i, row := range rows {
		_ = f.SetSheetRow("Sheet1", axis(1, i+1), &row)
	}
	buf.Reset()
	_ = f.Write(&buf)
	res, err = ParseDrillPlans(&buf, i18n.AR)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 2 || res.Skipped != 3 || len(res.Warnings) != 4 {
		t.Fatalf("rows %d skipped %d warnings %v", len(res.Rows), res.Skipped, res.Warnings)
	}
	if a := res.Rows[0]; a.No != 7 || a.Contractor != "عزام الشريف" || a.Target != 2 || a.Site != "عرفات" || a.Expected == "" {
		t.Fatalf("row 7: %+v", a)
	}
	if b := res.Rows[1]; b.Target != 1 || b.Location != "مبنى 3" {
		t.Fatalf("row 9: %+v", b)
	}
}
