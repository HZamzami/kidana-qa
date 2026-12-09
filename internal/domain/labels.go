package domain

// Arabic labels for enum values stored in the database. Keeping them here
// (not in templates) means the UI, Excel export and reports always agree.

// WOTypeOrder lists the four kinds of maintenance in display order.
var WOTypeOrder = []string{"PM", "CM", "EM", "PdM"}

var WOTypeLabels = map[string]string{
	"PM":  "صيانة وقائية (PM)",
	"CM":  "صيانة تصحيحية (CM)",
	"EM":  "صيانة طارئة (EM)",
	"PdM": "صيانة تنبؤية (PdM)",
}

// ScheduledType reports whether a maintenance kind is planned ahead (PM, PdM),
// so its date is a schedule rather than a due date worked out from priority.
func ScheduledType(t string) bool { return t == "PM" || t == "PdM" }

var PriorityOrder = []string{"normal", "high", "emergency"}

var PriorityLabels = map[string]string{
	"normal":    "عادي",
	"high":      "عالي",
	"emergency": "طارئ",
}

var FindingStatusOrder = []string{"open", "in_progress", "responded", "closed"}

var FindingStatusLabels = map[string]string{
	"open":        "مفتوحة",
	"in_progress": "قيد المعالجة",
	"responded":   "بانتظار التحقق",
	"closed":      "مغلقة",
}

// RootCauseOrder lists finding root-cause categories in display order.
var RootCauseOrder = []string{"people", "procedure", "materials", "equipment", "supervision", "design", "external", "other"}

var RootCauseLabels = map[string]string{
	"people":      "الأفراد والتدريب",
	"procedure":   "الإجراء",
	"materials":   "المواد وقطع الغيار",
	"equipment":   "المعدات والأدوات",
	"supervision": "الإشراف",
	"design":      "التصميم والموقع",
	"external":    "جهة خارجية",
	"other":       "أخرى",
}

var SeverityLabels = map[string]string{
	"normal":   "عادية",
	"critical": "حرجة",
}

// RoleOrder lists the roles an admin can give. "contractor" remains in
// RoleLabels only to name old accounts; contractors work in Maximo.
// "drill_evaluator" is the seasonal فرضيات evaluator: الفرضيات only.
var RoleOrder = []string{"admin", "inspector", "drill_evaluator", "viewer"}

var RoleLabels = map[string]string{
	"admin":           "مدير النظام",
	"inspector":       "مدقق",
	"drill_evaluator": "مقيّم فرضيات",
	"viewer":          "مشاهد",
	"contractor":      "مقاول",
}

// Label returns m[key], or key itself when there is no label.
func Label(m map[string]string, key string) string {
	if v, ok := m[key]; ok {
		return v
	}
	return key
}

// AuditEntityLabels name what a change-history entry is about.
var AuditEntityLabels = map[string]string{ //nolint:gosec // labels, not credentials
	"work_order": "أمر العمل", "inspection": "فحص", "finding": "ملاحظة", "assignment": "تكليف",
	"attachment": "صورة", "asset": "أصل", "user": "مستخدم", "sampling_rule": "قاعدة عينة",
	"checklist_template": "قائمة فحص", "import": "استيراد", "sites": "موقع", "systems": "منظومة",
	"asset-groups": "مجموعة أصل", "contractors": "مقاول", "sla": "مدة المعالجة", "api_token": "مفتاح API",
	"signature": "توقيع", "signature_request": "طلب توقيع", "incident": "بلاغ حادث",
}

// AuditActionLabels describe what happened in a change-history entry.
var AuditActionLabels = map[string]string{ //nolint:gosec // labels, not credentials
	"created": "أُنشئ", "updated": "عُدّل", "deleted": "حُذف", "started": "بدأ", "submitted": "أُرسل",
	"reopened": "أُعيد فتحه", "draft_deleted": "حُذفت المسودة", "closed": "أُغلقت", "verified": "تم التحقق وأُغلقت",
	"responded": "ردّ المقاول", "response_rejected": "لم يُقبل الرد", "bulk_updated": "تعديل جماعي",
	"status_auto": "تغيّرت الحالة تلقائياً", "claimed": "أُخذ التكليف", "cancelled": "أُلغي", "uploaded": "رُفعت",
	"annotated": "رُسم عليها", "login": "دخول", "login_sso": "دخول موحّد", "login_recovery_code": "دخول برمز استرداد",
	"password_changed": "غيّر كلمة المرور", "password_reset": "كلمة مرور مؤقتة", "password_reset_link": "رابط إعادة تعيين",
	"password_reset_used": "استُخدم رابط إعادة التعيين", "password_reset_requested": "طلب إعادة تعيين",
	"2fa_enabled": "فعّل التحقق بخطوتين", "2fa_disabled": "أوقف التحقق بخطوتين", "2fa_reset_by_admin": "أوقف المدير التحقق بخطوتين",
	"2fa_recovery_codes": "رموز استرداد جديدة", "excel_import": "استيراد Excel", "used": "استُخدم",
	"signed": "وُقّع", "revoked": "أُلغي التوقيع", "requested": "طُلب توقيع المقاول", "declined": "رفض المقاول التوقيع",
	"signature_saved": "حفظ توقيعه", "signature_removed": "حذف توقيعه المحفوظ",
}

// AuditFieldLabels name the fields shown in a change's details.
var AuditFieldLabels = map[string]string{ //nolint:gosec // labels, not credentials
	"ref": "رقم أمر العمل", "type": "النوع", "site": "الموقع", "location": "الموقع التفصيلي", "system": "المنظومة",
	"asset_group": "مجموعة الأصل", "asset": "الأصل", "contractor": "المقاول", "technician": "الفني", "priority": "الأولوية",
	"description": "الوصف", "planned_date": "التاريخ المجدول", "actual_date": "التنفيذ الفعلي", "status": "الحالة",
	"corrective_action": "الإجراء التصحيحي", "owner": "المسؤول", "owner_user": "مسؤول المقاول", "due_date": "الإغلاق المستهدف",
	"severity": "الأهمية", "root_cause_category": "السبب الجذري", "root_cause": "تحليل السبب الجذري", "root_cause_other": "السبب الآخر",
	"from": "من", "to": "إلى", "score": "النتيجة", "passed": "مطابق", "reason": "السبب", "stage": "المرحلة",
	"purpose": "نوع التوقيع", "method": "طريقة التوقيع", "signer": "الموقّع", "code": "رمز التحقق",
	"lat": "خط العرض", "lng": "خط الطول",
}

// SignPurposeLabels name who a signature is from.
var SignPurposeLabels = map[string]string{
	"inspector":        "توقيع المدقق",
	"contractor_rep":   "توقيع ممثل المقاول",
	"quality_approval": "اعتماد إدارة الجودة",
	"record_inspector": "توقيع المدقق على المحضر",
	"record_rep":       "توقيع ممثل المقاول على المحضر",
}

// ViolationTypeOrder: the kind of violation a محضر إثبات حالة records.
var ViolationTypeOrder = []string{"safety", "no_permit", "workmanship", "materials", "damage", "environment", "absence", "other"}

var ViolationTypeLabels = map[string]string{
	"safety":      "مخالفة سلامة",
	"no_permit":   "العمل بدون تصريح",
	"workmanship": "سوء تنفيذ",
	"materials":   "مواد غير مطابقة أو غير معتمدة",
	"damage":      "إتلاف ممتلكات",
	"environment": "مخالفة بيئية أو نظافة",
	"absence":     "عدم حضور أو ترك الموقع",
	"other":       "أخرى",
}

var RecordStatusLabels = map[string]string{
	"draft":  "مسودة",
	"signed": "موقّع",
}

// SignMethodLabels name how a signature was made.
var SignMethodLabels = map[string]string{
	"drawn":    "رسم باليد",
	"typed":    "اسم مكتوب",
	"uploaded": "صورة مرفوعة",
	"saved":    "التوقيع المحفوظ",
	"legacy":   "توقيع سابق",
}

// SigStateLabels name the result of checking a signature.
var SigStateLabels = map[string]string{
	"valid":    "توقيع سليم",
	"modified": "عُدّل السجل بعد التوقيع",
	"invalid":  "بيانات التوقيع غير سليمة",
	"revoked":  "توقيع ملغى",
	"legacy":   "توقيع سابق غير موثّق",
}

// SignRequestLabels name the state of a remote signing request.
var SignRequestLabels = map[string]string{
	"pending":   "بانتظار توقيع المقاول",
	"signed":    "وقّع المقاول",
	"declined":  "رفض المقاول التوقيع",
	"cancelled": "أُلغي الطلب",
}

// ---------------------------------------------------------------- safety incidents

var IncidentKindOrder = []string{"near_miss", "lta"}

var IncidentKindLabels = map[string]string{
	"near_miss": "حادث وشيك (Near Miss)",
	"lta":       "حادث مهدر للوقت (LTA)",
}

// IncidentKindHints explain each kind in plain words on the report form.
var IncidentKindHints = map[string]string{
	"near_miss": "لم يُصب أحد، لكن كان يمكن أن يحدث",
	"lta":       "حادث تسبب في ضياع وقت عمل أو توقف العمل، سواء نتجت عنه إصابة أم لا",
}

var IncidentStatusOrder = []string{"open", "closed"}

var IncidentStatusLabels = map[string]string{
	"open":   "مفتوح",
	"closed": "مغلق",
}

// IncidentEventOrder: what happened (ESAW "deviation" / OSHA event, simplified).
var IncidentEventOrder = []string{"slip_trip", "fall_height", "struck_by", "caught", "electric", "burn",
	"chemical", "manual_handling", "cut", "vehicle", "fire", "heat", "other"}

var IncidentEventLabels = map[string]string{
	"slip_trip":       "انزلاق أو تعثّر",
	"fall_height":     "سقوط من ارتفاع",
	"struck_by":       "اصطدام أو سقوط جسم",
	"caught":          "انحشار بين أجزاء",
	"electric":        "صعق كهربائي",
	"burn":            "حرق أو سطح ساخن",
	"chemical":        "تعرّض لمواد كيميائية",
	"manual_handling": "رفع أو حمل يدوي",
	"cut":             "جرح من أداة",
	"vehicle":         "مركبة أو معدة متحركة",
	"fire":            "حريق",
	"heat":            "إجهاد حراري",
	"other":           "أخرى",
}

var PotentialSeverityOrder = []string{"minor", "serious", "major"}

var PotentialSeverityLabels = map[string]string{
	"minor":   "إصابة بسيطة",
	"serious": "إصابة خطيرة",
	"major":   "وفاة أو ضرر كبير",
}

var LikelihoodOrder = []string{"unlikely", "possible", "likely"}

var LikelihoodLabels = map[string]string{
	"unlikely": "مستبعد",
	"possible": "ممكن",
	"likely":   "مرجّح",
}

var RiskOrder = []string{"low", "medium", "high"}

var RiskLabels = map[string]string{
	"low":    "خطورة منخفضة",
	"medium": "خطورة متوسطة",
	"high":   "خطورة عالية",
}

var EmployerOrder = []string{"contractor", "kidana", "other"}

var EmployerLabels = map[string]string{
	"contractor": "المقاول",
	"kidana":     "كدانة",
	"other":      "جهة أخرى",
}

// InjuryOrder: nature of the injury (ESAW, simplified).
var InjuryOrder = []string{"cut", "fracture", "sprain", "burn", "bruise", "electric", "eye", "heat", "other"}

var InjuryLabels = map[string]string{
	"cut":      "جرح",
	"fracture": "كسر",
	"sprain":   "التواء أو شد عضلي",
	"burn":     "حرق",
	"bruise":   "رضّ أو كدمة",
	"electric": "صعقة كهربائية",
	"eye":      "إصابة في العين",
	"heat":     "إجهاد حراري",
	"other":    "أخرى",
}

var BodyPartOrder = []string{"head", "eye", "hand", "arm", "back", "torso", "leg", "multiple"}

var BodyPartLabels = map[string]string{
	"head":     "الرأس",
	"eye":      "العين",
	"hand":     "اليد أو الأصابع",
	"arm":      "الذراع",
	"back":     "الظهر",
	"torso":    "الصدر أو البطن",
	"leg":      "الساق أو القدم",
	"multiple": "أكثر من موضع",
}

var TreatmentOrder = []string{"first_aid", "transfer"}

var TreatmentLabels = map[string]string{
	"first_aid": "إسعاف أولي في الموقع",
	"transfer":  "نقل إلى مستشفى أو عيادة",
}

// ExternalIssuerOrder: who issued an external report attached to a safety
// report (section 5).
var ExternalIssuerOrder = []string{"police", "civil_defense", "red_crescent", "municipality", "other"}

var ExternalIssuerLabels = map[string]string{
	"police":        "الشرطة",
	"civil_defense": "الدفاع المدني",
	"red_crescent":  "الهلال الأحمر",
	"municipality":  "الأمانة أو البلدية",
	"other":         "أخرى",
}

// IncidentFactorOrder: contributing factors (unsafe acts and conditions).
var IncidentFactorOrder = []string{"ppe", "permit", "procedure", "housekeeping", "equipment", "training",
	"supervision", "environment", "other"}

var IncidentFactorLabels = map[string]string{
	"ppe":          "عدم لبس معدات الوقاية",
	"permit":       "لا يوجد تصريح أو عزل للطاقة",
	"procedure":    "عدم اتباع الإجراء",
	"housekeeping": "سوء ترتيب الموقع",
	"equipment":    "أداة أو معدة معيبة",
	"training":     "نقص التدريب",
	"supervision":  "ضعف الإشراف",
	"environment":  "الطقس أو الحرارة أو الإضاءة",
	"other":        "أخرى",
}

// الفرضيات (contractor response drills).
var DrillStatusOrder = []string{"planned", "draft", "submitted"}

var DrillStatusLabels = map[string]string{
	"planned":   "مخطط لها",
	"draft":     "قيد التنفيذ",
	"submitted": "مكتملة",
}

var DrillResultLabels = map[string]string{
	DrillPass:    "تم",
	DrillPartial: "تم جزئياً",
	DrillFail:    "لم يتم",
	DrillNA:      "لا ينطبق",
}

var DrillReasonLabels = map[string]string{
	ReasonNoShow:  "لم يحضر المقاول",
	"not_started": "لم يباشر البلاغ",
	"late":        "تأخر",
	"no_tools":    "نقص الأدوات والمعدات",
	"no_ppe":      "لم يلتزم بالسلامة",
	"poor_work":   "تنفيذ غير صحيح",
	"other":       "أخرى",
}

// Services available on site during the فرضية.
var DrillServiceOrder = []string{"both", "power", "water", "none"}

var DrillServiceLabels = map[string]string{
	"both":  "مياه وكهرباء",
	"power": "كهرباء فقط",
	"water": "مياه فقط",
	"none":  "لا توجد خدمات",
}

// UtilityLabels names the services of توفر الخدمات.
var UtilityLabels = map[string]string{
	UtilityPower: "الكهرباء",
	UtilityWater: "المياه",
}

// WaterPointLabels names the water points.
var WaterPointLabels = map[string]string{
	"mist":     "الرذاذ",
	"drinking": "المشارب",
	"coolers":  "البرادات",
	"tents":    "الخيام",
	"towers":   "الأبراج",
	"other":    "أخرى",
}
