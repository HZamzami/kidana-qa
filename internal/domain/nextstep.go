package domain

// NextStep tells everyone looking at a work order what has to happen next,
// in plain words, so nobody has to work it out from statuses and dates.

// StepInput summarises a work order for NextStep.
type StepInput struct {
	Status            WOStatus
	DraftDuring       bool // a during-work inspection is in progress
	DraftAfter        bool // an after-work inspection is in progress
	HasDuring         bool // a during-work inspection was submitted
	HasAfter          bool // an after-work inspection was submitted
	LatestAfterPassed bool
	OpenFindings      int // not closed
	Responded         int // waiting for the inspector to verify
	Approved          bool
	DuringAssigned    bool   // an open during-work assignment exists
	DuringAssignee    string // its inspector's name ("" = open to anyone)
}

// Step is the next action. Action names what the gold button does:
// continue_during, continue_after, start_after, verify, approve, or "" when
// there is nothing to press. Tone is good, warn, bad or neutral.
type Step struct {
	Title, Hint string
	Action      string
	Tone        string
	Progress    int     // last stage reached: 0 created · 1 during · 2 after · 3 accepted
	Done        [4]bool // which stages really happened: created, during, after passed, accepted
	Count       int     // the number the title refers to, if any
	HintArg     string  // fills a %s in Hint (a person's name)
}

// NextStep works out the next action. Labels are Arabic; views translate.
// Unsent drafts come first, even on an accepted order, so none is forgotten.
func NextStep(in StepInput) Step {
	st := nextStep(in)
	st.Done = [4]bool{true, in.HasDuring, in.HasAfter && in.LatestAfterPassed, in.Status == WOAccepted}
	return st
}

func nextStep(in StepInput) Step {
	progress := 0
	if in.HasDuring {
		progress = 1
	}
	if in.HasAfter {
		progress = 2
	}
	pending := "يوجد فحص بدأ ولم يُرسل بعد."
	if in.Status == WOAccepted {
		pending = "أمر العمل معتمد، لكن هذا الفحص بدأ ولم يُرسل. أرسله أو احذف المسودة."
	}
	switch {
	case in.Status == WOCancelled:
		return Step{Title: "أمر العمل ملغى", Hint: "لا يلزم أي إجراء.", Tone: "neutral", Progress: progress}
	case in.DraftAfter:
		return Step{Title: "أكمل فحص بعد التنفيذ", Hint: pending, Action: "continue_after", Tone: "warn", Progress: progress}
	case in.DraftDuring:
		return Step{Title: "أكمل فحص أثناء التنفيذ", Hint: pending, Action: "continue_during", Tone: "warn", Progress: progress}
	case in.Status == WOAccepted && in.Approved:
		return Step{Title: "اكتمل أمر العمل واعتمدته إدارة الجودة", Hint: "لا يلزم أي إجراء.", Tone: "good", Progress: 3}
	case in.Status == WOAccepted:
		return Step{Title: "معتمد — بانتظار اعتماد إدارة الجودة", Hint: "اجتاز فحص بعد التنفيذ ولا توجد ملاحظات مفتوحة. يوقّع مدير النظام الاعتماد النهائي.",
			Action: "approve", Tone: "good", Progress: 3}
	case in.Responded > 0:
		return Step{Title: "ردّ المقاول — تحقق من المعالجة", Hint: "راجع رد المقاول وصوره، ثم اقبل أو أعد الملاحظة.",
			Action: "verify", Tone: "warn", Progress: progress, Count: in.Responded}
	case in.HasAfter && !in.LatestAfterPassed && in.OpenFindings > 0:
		return Step{Title: "بانتظار المقاول لمعالجة الملاحظات", Hint: "بعد المعالجة يلزم فحص بعد التنفيذ جديد.",
			Tone: "bad", Progress: progress, Count: in.OpenFindings}
	case in.HasAfter && !in.LatestAfterPassed:
		return Step{Title: "مطلوب إعادة فحص بعد التنفيذ", Hint: "آخر فحص بعد التنفيذ غير مطابق.", Action: "start_after", Tone: "bad", Progress: progress}
	case in.HasAfter && in.OpenFindings > 0:
		return Step{Title: "بانتظار المقاول لمعالجة الملاحظات", Hint: "يُعتمد أمر العمل تلقائياً عند إغلاق آخر ملاحظة.",
			Tone: "warn", Progress: progress, Count: in.OpenFindings}
	case in.HasDuring:
		return Step{Title: "ابدأ فحص بعد التنفيذ عند انتهاء العمل", Hint: "تم فحص أثناء التنفيذ. الخطوة التالية التحقق من النتيجة.",
			Action: "start_after", Tone: "neutral", Progress: progress}
	case in.DuringAssigned:
		st := Step{Title: "بانتظار فحص أثناء التنفيذ", Hint: "الفحص متاح لأي مدقق يأخذه.", Action: "start_during", Tone: "neutral", Progress: progress}
		if in.DuringAssignee != "" {
			st.Hint, st.HintArg = "مسند إلى: %s", in.DuringAssignee
		}
		return st
	default:
		return Step{Title: "لم يُفحص بعد", Hint: "ابدأ فحص أثناء التنفيذ إن كان العمل جارياً، أو فحص بعد التنفيذ إن انتهى.",
			Action: "start_after", Tone: "neutral", Progress: progress}
	}
}
