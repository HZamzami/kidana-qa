package domain

import "testing"

func TestSplitSiteLocation(t *testing.T) {
	for in, want := range map[string][2]string{
		"منى - قسم أ":      {"منى", "قسم أ"},
		"عرفات – المسار 3": {"عرفات", "المسار 3"},
		"مزدلفة":           {"مزدلفة", ""},
		"  منى-مخيم 12 ":   {"منى", "مخيم 12"},
	} {
		if s, l := SplitSiteLocation(in); s != want[0] || l != want[1] {
			t.Errorf("%q: %q %q", in, s, l)
		}
	}
}

func TestParseExpectedBullets(t *testing.T) {
	text := "•    تأمين الموقع: تم تأمين موقع العمل\n• فحص مصدر التغذية الرئيسي: تم التحقق\n\n- إعادة التشغيل\n• تأمين الموقع: مكرر\n1) استقرار الخدمة: لا انقطاع"
	got := ParseExpectedBullets(text)
	if len(got) != 4 || got[0] != (CriterionLine{"تأمين الموقع", "تم تأمين موقع العمل"}) ||
		got[2] != (CriterionLine{"إعادة التشغيل", ""}) || got[3].Label != "استقرار الخدمة" {
		t.Fatalf("%+v", got)
	}
}

func TestParseTestStepsAndMatch(t *testing.T) {
	text := `يتم تنفيذ اختبار الفرضية كما يلي:
الاختبار الأول: تأمين الموقع
يقوم فريق الصيانة بتأمين منطقة العمل.
الاختبار الثالث: تشغيل مصدر الطاقة الاحتياطية (في حال لم يعمل اوتوماتيكيا)
يتحقق الفريق من مفتاح النقل التلقائي ATS.
ويشغّل المولد.
الاختبار الثامن: التأكد من استقرار الكهرباء
يراقب الفريق النظام.`
	steps := ParseTestSteps(text)
	if len(steps) != 3 || steps[0].Name != "تأمين الموقع" || steps[1].Text != "يتحقق الفريق من مفتاح النقل التلقائي ATS.\nويشغّل المولد." {
		t.Fatalf("%+v", steps)
	}
	for label, want := range map[string]string{
		"تأمين الموقع":                 "يقوم فريق الصيانة بتأمين منطقة العمل.",
		"تشغيل مصدر الطاقة الاحتياطية": steps[1].Text,
		"استقرار الكهرباء":             "يراقب الفريق النظام.",
		"إجراءات السلامة":              "",
	} {
		if got := MatchStep(label, steps); got != want {
			t.Errorf("%s: %q", label, got)
		}
	}
}

func TestValidatePlanAndProgress(t *testing.T) {
	if e := ValidatePlan(PlanInput{No: 1, Target: 3, HasScenario: true}); len(e) != 0 {
		t.Fatal(e)
	}
	if e := ValidatePlan(PlanInput{No: 0, Target: 101}); e["plan_no"] == "" || e["target_runs"] == "" || e["scenario_id"] == "" {
		t.Fatal(e)
	}
	p := PlanProgress{Done: 1, Target: 3}
	if !p.Behind() || int(p.Pct()) != 33 || (PlanProgress{Done: 5, Target: 3}).Pct() != 100 || (PlanProgress{}).Pct() != -1 {
		t.Fatal("progress")
	}
	if !SameLabel("التأكد من سلامة الركاب", "التاكد من سلامه الركاب") {
		t.Fatal("same label")
	}
}
