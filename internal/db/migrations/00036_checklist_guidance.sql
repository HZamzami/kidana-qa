-- +goose Up
-- Guidance in inspections (كيف أتحقق؟) and checklists per asset group,
-- built from the Mina SOPs (SOP-MIN-…); groups without an SOP follow global
-- practice. Each asset group gets a during-work list (safety first, then the
-- SOP's PM/OP steps) and an after-work list (a test against the SOP's
-- section 14 acceptance values, then specific checks). A group that already
-- has an active checklist for a stage keeps it.
ALTER TABLE template_criteria
    ADD COLUMN guidance    text NOT NULL DEFAULT '',
    ADD COLUMN guidance_en text NOT NULL DEFAULT '';
ALTER TABLE checklist_templates
    ADD COLUMN sop    text NOT NULL DEFAULT '',
    ADD COLUMN sop_en text NOT NULL DEFAULT '';

-- The general checklists.
UPDATE checklist_templates SET
    sop = 'القائمة العامة لكل الأصول التي ليس لها قائمة خاصة. ارجع إلى إجراء التشغيل الموحد (SOP) للأصل إن وُجد، وإلا إلى توصيات المصنّع.',
    sop_en = 'The general list for every asset without its own list. Refer to the asset''s SOP if there is one, otherwise to the manufacturer''s guidance.'
WHERE asset_group_id IS NULL AND sop = ''
  AND NOT EXISTS (SELECT 1 FROM checklist_template_systems s WHERE s.template_id = checklist_templates.id);
UPDATE template_criteria c SET guidance = v.g, guidance_en = v.ge
FROM (VALUES
    ('D1', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.'),
    ('D2', 'قارن الخطوات المنفذة بإجراء التشغيل الموحد (SOP) أو طريقة العمل المعتمدة وبند الصيانة في أمر العمل. خطوة محذوفة أو مختصرة = غير مطابق.', 'Compare the steps done with the SOP or approved method statement and the work order task. A skipped or shortened step is non-compliant.'),
    ('D3', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.'),
    ('D4', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.'),
    ('D5', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.'),
    ('D6', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).'),
    ('A1', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.'),
    ('A2', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.'),
    ('A3', 'كل بنود قائمة الصيانة معبأة، والقراءات مسجلة بأرقام لا بكلمة «سليم»، وكل قراءة ضمن الحد المقبول.', 'Every maintenance checklist item is filled in, readings are recorded as numbers rather than just “OK”, and each is within its limit.'),
    ('A4', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.'),
    ('A5', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.'),
    ('A6', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.')
) AS v(code, g, ge), checklist_templates t
WHERE c.template_id = t.id AND c.code = v.code AND c.guidance = ''
  AND t.asset_group_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM checklist_template_systems s WHERE s.template_id = t.id);

-- Asset groups from the SOPs that aren't in the list yet.
INSERT INTO asset_groups (name, name_en, sort)
SELECT v.name, v.name_en, (SELECT COALESCE(max(sort), 0) FROM asset_groups) + v.n
FROM (VALUES
    ('لوحات التحكم SCADA', 'SCADA control panels', 1),
    ('الخيام', 'Tents', 2),
    ('الأسوار والممرات', 'Fences and walkways', 3),
    ('الجدران الاستنادية', 'Retaining walls', 4),
    ('خزانات الكيروسين', 'Kerosene tanks', 5),
    ('المواقد', 'Stoves', 6),
    ('مراوح الشفط', 'Exhaust fans', 7),
    ('غرف التبريد والتجميد', 'Cold rooms and freezers', 8)
) AS v(name, name_en, n)
WHERE NOT EXISTS (SELECT 1 FROM asset_groups g WHERE g.name = v.name);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'لوحات التوزيع الكهربائية'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — لوحات التوزيع الكهربائية — الإصدار 1', true, g.id, n.id, 'إجراءات التشغيل الموحدة SOP-MIN-ELEC-001 (لوحات الإنارة LP) و002 (اللوحات الرئيسية MDB) و003 (لوحات التوزيع DP) و004 (اللوحات الرئيسية الاحتياطية MDB-R). أثناء التنفيذ: الصيانة الوقائية (PM) والتشغيلية (OP) بعد العزل. بعد التنفيذ: قيم القبول في البند 14.', 'SOPs SOP-MIN-ELEC-001 (lighting panels), 002 (main boards), 003 (distribution boards) and 004 (standby main boards). During: preventive and operational maintenance after isolation. After: the acceptance values in section 14.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
عزل اللوحة من القاطع المغذّي وإقفاله، واختبار انعدام الجهد بجهاز معتمد، وملابس الحماية من القوس الكهربائي (NFPA 70E) وعدد معزولة.
المرجع: SOP-MIN-ELEC-001/002/003/004', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate the board at its feeder breaker and lock it, prove it dead with an approved tester, arc-flash clothing (NFPA 70E) and insulated tools.
Reference: SOP-MIN-ELEC-001/002/003/004', 25, true, 1),
    ('D2', 'ربط المسامير والوصلات بالعزم المحدد', 'Bolts and terminals torqued to spec', 'يُربط كل مسمار بمفتاح عزم حسب جدول الشركة المصنّعة، ويُعلَّم بعد الربط. اطلب رؤية مفتاح العزم.
المرجع: SOP-MIN-ELEC-001/002/003/004', 'Each bolt is tightened with a torque wrench to the manufacturer''s table and marked afterwards. Ask to see the torque wrench.
Reference: SOP-MIN-ELEC-001/002/003/004', 12, false, 2),
    ('D3', 'تنظيف اللوحة وفحص العزل والقضبان', 'Board cleaned, insulation and busbars checked', 'إزالة الغبار بالشفط لا بالنفخ، وفحص القضبان والكابلات بحثاً عن تغير لون أو آثار حرارة أو شقوق في العزل.
المرجع: SOP-MIN-ELEC-001/002/003/004', 'Dust removed by vacuum, not blowing; busbars and cables checked for discolouration, heat marks or cracked insulation.
Reference: SOP-MIN-ELEC-001/002/003/004', 12, false, 3),
    ('D4', 'قياس العزل والتأريض وتسجيلهما', 'Insulation and earth measured and recorded', 'قياس مقاومة العزل بجهاز ميجر 1000 فولت مستمر، ومقاومة التأريض، وتسجيل الأرقام في أمر العمل.
المرجع: SOP-MIN-ELEC-001/002/003/004', 'Insulation resistance measured with a 1000 V DC megger, earth resistance measured, numbers recorded on the work order.
Reference: SOP-MIN-ELEC-001/002/003/004', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'لوحات التوزيع الكهربائية'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — لوحات التوزيع الكهربائية — الإصدار 1', true, g.id, n.id, 'إجراءات التشغيل الموحدة SOP-MIN-ELEC-001 (لوحات الإنارة LP) و002 (اللوحات الرئيسية MDB) و003 (لوحات التوزيع DP) و004 (اللوحات الرئيسية الاحتياطية MDB-R). أثناء التنفيذ: الصيانة الوقائية (PM) والتشغيلية (OP) بعد العزل. بعد التنفيذ: قيم القبول في البند 14.', 'SOPs SOP-MIN-ELEC-001 (lighting panels), 002 (main boards), 003 (distribution boards) and 004 (standby main boards). During: preventive and operational maintenance after isolation. After: the acceptance values in section 14.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• مقاومة العزل ≥ 5 ميجا أوم عند 1000 فولت مستمر
• فرق الحرارة بين الأطوار أقل من 10°م، وأقل من 30°م فوق المحيط (حد الكابلات PVC ‏70°م وXLPE ‏90°م)
• تفاوت التيار بين الأطوار لا يتجاوز ±10% من المتوسط
• تيار التشغيل ضمن ±10% من القيمة المقننة دون تجاوز سعة الكابل
• مقاومة التأريض أقل من 5 أوم
• نجاح اختبار الفصل الميكانيكي والكهربائي للقواطع 100%
المرجع: SOP-MIN-ELEC-001/002/003/004', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Insulation resistance ≥ 5 MΩ at 1000 V DC
• Temperature difference between phases under 10 °C and under 30 °C above ambient (cable limit PVC 70 °C, XLPE 90 °C)
• Phase current imbalance within ±10% of the average
• Operating current within ±10% of rating without exceeding cable capacity
• Earth resistance under 5 Ω
• Breaker mechanical and electrical trip test 100% pass
Reference: SOP-MIN-ELEC-001/002/003/004', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'فحص حراري بالأشعة تحت الحمراء تحت الحمل', 'Thermal scan under load', 'بعد التشغيل بالحمل: صورة حرارية للوصلات والقواطع. لا نقطة ساخنة، والفرق بين الأطوار أقل من 10°م.
المرجع: SOP-MIN-ELEC-001/002/003/004', 'After running under load: a thermal image of terminals and breakers. No hot spot, phase difference under 10 °C.
Reference: SOP-MIN-ELEC-001/002/003/004', 10, false, 3),
    ('A4', 'اتزان التيار بين الأطوار', 'Phase current balance', 'قِس تيار كل طور بالكلّاب. الفرق عن المتوسط لا يتجاوز 10%.
المرجع: SOP-MIN-ELEC-001/002/003/004', 'Measure each phase with a clamp meter. Within 10% of the average.
Reference: SOP-MIN-ELEC-001/002/003/004', 10, false, 4),
    ('A5', 'اختبار فصل القواطع والحمايات', 'Breaker and protection trip test', 'اختبار فصل القواطع والحمايات (ومنها حماية التسرب الأرضي) ميكانيكياً وكهربائياً: كلها تعمل.
المرجع: SOP-MIN-ELEC-001/002/003/004', 'Breakers and protections (including earth leakage) tripped mechanically and electrically: all work.
Reference: SOP-MIN-ELEC-001/002/003/004', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'لوحات التحكم SCADA'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — لوحات التحكم SCADA — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-ELEC-005 (لوحات SCADA). يشمل جهد التشغيل، والوصلات، والاتصال بغرفة التحكم ودقة القراءات.', 'SOP SOP-MIN-ELEC-005 (SCADA panels): supply voltage, terminals, the link to the control room and reading accuracy.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
عزل تغذية اللوحة وإقفالها، وحماية الإلكترونيات من الكهرباء الساكنة، وإبلاغ غرفة التحكم قبل فصل أي إشارة.
المرجع: SOP-MIN-ELEC-005', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate and lock the panel supply, protect electronics from static, and tell the control room before disconnecting any signal.
Reference: SOP-MIN-ELEC-005', 25, true, 1),
    ('D2', 'فحص الوصلات والتأريض داخل اللوحة', 'Terminals and earthing inside the panel', 'شد الوصلات، وفحص أسلاك التأريض والشاشات (Shield)، ولا أسلاك عشوائية.
المرجع: SOP-MIN-ELEC-005', 'Terminals tightened, earth and shield wires checked, no loose wiring.
Reference: SOP-MIN-ELEC-005', 12, false, 2),
    ('D3', 'التنسيق مع غرفة التحكم', 'Coordination with the control room', 'الفني أبلغ غرفة التحكم قبل العمل، والإشارات المفصولة مسجلة لإعادتها.
المرجع: SOP-MIN-ELEC-005', 'The technician told the control room before starting, and disconnected signals are listed for reconnection.
Reference: SOP-MIN-ELEC-005', 12, false, 3),
    ('D4', 'قياس جهد التشغيل ومقاومة العزل', 'Supply voltage and insulation measured', 'جهد التشغيل ضمن ±10% من الاسمي، والعزل لا يقل عن 1 ميجا أوم لكل 1000 فولت.
المرجع: SOP-MIN-ELEC-005', 'Supply voltage within ±10% of nominal, insulation at least 1 MΩ per 1000 V.
Reference: SOP-MIN-ELEC-005', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'لوحات التحكم SCADA'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — لوحات التحكم SCADA — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-ELEC-005 (لوحات SCADA). يشمل جهد التشغيل، والوصلات، والاتصال بغرفة التحكم ودقة القراءات.', 'SOP SOP-MIN-ELEC-005 (SCADA panels): supply voltage, terminals, the link to the control room and reading accuracy.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• جهد التشغيل ضمن ±10% من الاسمي
• ارتفاع حرارة الوصلات لا يتجاوز 15% عن المماثلة
• عزل الكابلات ≥ 1 ميجا أوم لكل 1000 فولت
• التأريض ≤ 1 أوم أو حسب التصميم
• زمن استجابة الأوامر من SCADA دون تأخير ملحوظ
• انحراف قراءات أجهزة القياس ≤ ±1% عن الفعلية
• توفر النظام والاتصال ≥ 99% شهرياً
المرجع: SOP-MIN-ELEC-005', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Supply voltage within ±10% of nominal
• Terminal temperature rise no more than 15% above similar terminals
• Cable insulation ≥ 1 MΩ per 1000 V
• Earth ≤ 1 Ω or as designed
• SCADA command response without noticeable delay
• Meter reading deviation ≤ ±1% of actual
• System and link availability ≥ 99% per month
Reference: SOP-MIN-ELEC-005', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'استجابة الأوامر من غرفة التحكم', 'Commands from the control room', 'اطلب من غرفة التحكم إرسال أمر تشغيل وإيقاف: يُنفذ دون تأخير ملحوظ.
المرجع: SOP-MIN-ELEC-005', 'Ask the control room to send a start and stop command: carried out without noticeable delay.
Reference: SOP-MIN-ELEC-005', 10, false, 3),
    ('A4', 'دقة القراءات المعروضة', 'Displayed readings accurate', 'قارن قراءة الشاشة بقراءة جهاز قياس محمول: الفرق لا يتجاوز 1%.
المرجع: SOP-MIN-ELEC-005', 'Compare the screen reading with a handheld meter: within 1%.
Reference: SOP-MIN-ELEC-005', 10, false, 4),
    ('A5', 'لا إنذارات اتصال', 'No communication alarms', 'لا إنذار فقد اتصال في غرفة التحكم بعد إعادة اللوحة للخدمة.
المرجع: SOP-MIN-ELEC-005', 'No link-loss alarm in the control room after the panel is back in service.
Reference: SOP-MIN-ELEC-005', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'لوحات إنذار الحريق'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — لوحات إنذار الحريق — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-ELEC-006 (لوحات إنذار الحريق FACP) ومعيار NFPA 72. أبلغ الدفاع المدني وغرفة التحكم قبل أي اختبار.', 'SOP SOP-MIN-ELEC-006 (fire alarm control panels) and NFPA 72. Tell civil defence and the control room before any test.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
إبلاغ غرفة التحكم والدفاع المدني قبل العزل أو الاختبار، وتسجيل المناطق المعزولة، وعدم ترك النظام معطلاً دون مراقبة بديلة (Fire Watch).
المرجع: SOP-MIN-ELEC-006', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Tell the control room and civil defence before isolating or testing, list isolated zones, and never leave the system off without a fire watch.
Reference: SOP-MIN-ELEC-006', 25, true, 1),
    ('D2', 'فحص البطاريات ومصدر 24 فولت', 'Batteries and 24 V supply checked', 'قياس جهد البطاريات والشاحن، وتاريخ البطاريات ساري. الجهد مستقر 24 فولت ±2%.
المرجع: SOP-MIN-ELEC-006', 'Battery and charger voltage measured, batteries in date. Supply steady at 24 V ±2%.
Reference: SOP-MIN-ELEC-006', 12, false, 2),
    ('D3', 'اختبار عينة من الكواشف والكاسرات', 'Sample of detectors and call points tested', 'اختبار الكواشف بغاز أو حرارة الاختبار، والكاسر اليدوي بمفتاحه، وتسجيل كل جهاز مختبر.
المرجع: SOP-MIN-ELEC-006', 'Detectors tested with test smoke or heat, call points with their key, each device tested recorded.
Reference: SOP-MIN-ELEC-006', 12, false, 3),
    ('D4', 'قياس عزل الحلقات (SLC/NAC)', 'Loop insulation measured (SLC/NAC)', 'عزل الحلقات ≥ 10 ميجا أوم عند 250/500 فولت مستمر بعد فصل الأجهزة الحساسة.
المرجع: SOP-MIN-ELEC-006', 'Loop insulation ≥ 10 MΩ at 250/500 V DC with sensitive devices disconnected.
Reference: SOP-MIN-ELEC-006', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'لوحات إنذار الحريق'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — لوحات إنذار الحريق — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-ELEC-006 (لوحات إنذار الحريق FACP) ومعيار NFPA 72. أبلغ الدفاع المدني وغرفة التحكم قبل أي اختبار.', 'SOP SOP-MIN-ELEC-006 (fire alarm control panels) and NFPA 72. Tell civil defence and the control room before any test.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• استقرار جهد التغذية 24 فولت ±2%، والتموج أقل من 50 مللي فولت
• وصول إشارة الحريق من الكاشف أو الكاسر إلى اللوحة والأجهزة خلال 10 ثوانٍ (NFPA 72)
• عزل الحلقات ≥ 10 ميجا أوم عند 250/500 فولت
• زمن تأخير البيانات < 100 مللي ثانية دون فقد
• التأريض ≤ 1 أوم والاستمرارية ≤ 0.1 أوم
• صوت الإنذار أعلى من الضوضاء المحيطة بـ15 ديسيبل على الأقل (75 ديسيبل في غرف النوم)
• مصفوفة السبب والنتيجة تعمل 100% (إيقاف التكييف، فتح مخارج الدخان، تحرير الأبواب)
المرجع: SOP-MIN-ELEC-006', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• 24 V DC supply within ±2%, ripple under 50 mV
• Alarm from detector or call point reaches the panel and devices within 10 s (NFPA 72)
• Loop insulation ≥ 10 MΩ at 250/500 V
• Data latency < 100 ms with no loss
• Earth ≤ 1 Ω and continuity ≤ 0.1 Ω
• Sounder at least 15 dBA above ambient (75 dBA in sleeping areas)
• Cause and effect matrix works 100% (HVAC stop, smoke vents, door release)
Reference: SOP-MIN-ELEC-006', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'اختبار إنذار كامل من كاسر يدوي', 'Full alarm test from a call point', 'شغّل كاسراً يدوياً: الإنذار يصل اللوحة خلال 10 ثوانٍ وتعمل الصفارات والفلاشات.
المرجع: SOP-MIN-ELEC-006', 'Operate a call point: the alarm reaches the panel within 10 s and sounders and strobes work.
Reference: SOP-MIN-ELEC-006', 10, false, 3),
    ('A4', 'مصفوفة السبب والنتيجة', 'Cause and effect matrix', 'عند الإنذار: يتوقف التكييف، وتعمل مراوح الدخان، وتتحرر الأبواب حسب المصفوفة.
المرجع: SOP-MIN-ELEC-006', 'On alarm: HVAC stops, smoke fans run and doors release as the matrix says.
Reference: SOP-MIN-ELEC-006', 10, false, 4),
    ('A5', 'اللوحة طبيعية دون أعطال أو عزل', 'Panel normal with no faults or isolations', 'شاشة اللوحة «طبيعي»: لا أعطال ولا مناطق معزولة متبقية، والدفاع المدني أُبلغ بالعودة.
المرجع: SOP-MIN-ELEC-006', 'Panel shows normal: no faults or zones left isolated, civil defence told it is back.
Reference: SOP-MIN-ELEC-006', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'شبكات الرشاشات'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — شبكات الرشاشات — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-FIRE-001 (صناديق الحريق) وSOP-MIN-MECH-002 (غرف المحابس)، ومعيار NFPA 25.', 'SOPs SOP-MIN-FIRE-001 (fire hose cabinets) and SOP-MIN-MECH-002 (valve rooms), and NFPA 25.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
إبلاغ غرفة التحكم قبل إغلاق أي محبس، وتعليق بطاقة «محبس مغلق»، ومراقبة بديلة طوال مدة الإغلاق.
المرجع: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Tell the control room before closing any valve, hang a “valve closed” tag, and keep a fire watch for as long as it is closed.
Reference: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 25, true, 1),
    ('D2', 'فحص صناديق الحريق والخراطيم', 'Hose cabinets and hoses checked', 'الصندوق سليم ويُفتح بسهولة، والخرطوم ملفوف دون تشقق، والمحبس يفتح ويغلق دون تسريب.
المرجع: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 'Cabinet sound and opens easily, hose reeled with no cracks, valve opens and closes without leaking.
Reference: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 12, false, 2),
    ('D3', 'فحص محابس غرفة المحابس', 'Valve room valves checked', 'المحابس الرئيسية مفتوحة ومقفلة بسلسلة أو مراقبة بمفتاح (Tamper)، ولا تسريب من الحشوات.
المرجع: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 'Main valves open and chained or supervised by a tamper switch, no gland leaks.
Reference: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 12, false, 3),
    ('D4', 'قراءة ضغط الشبكة', 'Network pressure read', 'قراءة عداد الضغط وتسجيلها: بين 4 و6 بار.
المرجع: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 'Pressure gauge read and recorded: between 4 and 6 bar.
Reference: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'شبكات الرشاشات'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — شبكات الرشاشات — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-FIRE-001 (صناديق الحريق) وSOP-MIN-MECH-002 (غرف المحابس)، ومعيار NFPA 25.', 'SOPs SOP-MIN-FIRE-001 (fire hose cabinets) and SOP-MIN-MECH-002 (valve rooms), and NFPA 25.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• ضغط الشبكة 4–6 بار
• حساس سريان المياه (Flow switch) يعطي إنذاراً مع جريان المياه
• حساس المحبس (Tamper) يعطي إنذاراً عند إغلاق المحبس الرئيسي
• صندوق الحريق سليم دون صدمات، وبابه يُفتح بسهولة
• الخرطوم والوصلة بين المحبس والبكرة سليمة دون تسريب
• تسريب المياه: صفر
المرجع: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Network pressure 4–6 bar
• Flow switch alarms when water flows
• Tamper switch alarms when the main valve is closed
• Hose cabinet undamaged, door opens easily
• Hose and the valve-to-reel connection sound with no leak
• Water leaks: zero
Reference: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'اختبار حساس السريان', 'Flow switch test', 'افتح محبس الاختبار: يصل إنذار السريان إلى لوحة الحريق.
المرجع: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 'Open the test valve: the flow alarm reaches the fire panel.
Reference: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 10, false, 3),
    ('A4', 'المحابس الرئيسية مفتوحة', 'Main valves open', 'كل المحابس التي أغلقت أعيد فتحها وتأمينها، ولا إنذار Tamper.
المرجع: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 'Every valve that was closed is open and secured again, no tamper alarm.
Reference: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 10, false, 4),
    ('A5', 'لا تسريب', 'No leaks', 'لا تسريب من المحابس أو الوصلات أو الخراطيم، وأغطية الغرفة مغلقة.
المرجع: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 'No leaks from valves, joints or hoses, room covers closed.
Reference: SOP-MIN-FIRE-001 / SOP-MIN-MECH-002', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المصاعد والسلالم المتحركة'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — المصاعد والسلالم المتحركة — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-MECH-008 (السلالم المتحركة) وSOP-MIN-MECH-009 (المصاعد)، ومعيارا EN 81 وEN 115.', 'SOPs SOP-MIN-MECH-008 (escalators) and SOP-MIN-MECH-009 (elevators), and EN 81 and EN 115.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
إخراج المصعد أو السلم من الخدمة بلوحة «تحت الصيانة» وحواجز عند كل مدخل، وعزل المفتاح الرئيسي وإقفاله، ولا عمل في البئر دون الحاجز وتشغيل الفحص.
المرجع: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Take the lift or escalator out of service with an “under maintenance” sign and barriers at every entrance, lock off the main switch, and no pit work without the stop switch and inspection mode.
Reference: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 25, true, 1),
    ('D2', 'فحص دوائر ومفاتيح الأمان', 'Safety circuits and switches checked', 'كل مفاتيح الأمان (الطوارئ، الأبواب، الحاكم، المشط) تعمل، ولا توصيل مؤقت يتجاوز أي منها.
المرجع: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 'Every safety switch (emergency stop, doors, governor, comb) works, with no temporary bypass of any of them.
Reference: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 12, false, 2),
    ('D3', 'فحص السلسلة والبكرات أو الحبال والفرامل', 'Chain and rollers or ropes and brakes', 'لا تآكل أو تشققات، والشد والتزييت مناسبان، والفرامل تعمل.
المرجع: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 'No wear or cracks, correct tension and lubrication, brakes work.
Reference: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 12, false, 3),
    ('D4', 'تنظيف البئر وسقف الكابينة أو منصات السلم', 'Pit, car roof or escalator platforms cleaned', 'البئر وسقف الكابينة والمنصات نظيفة، ولا مواد قابلة للاشتعال.
المرجع: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 'Pit, car roof and platforms clean with no flammable materials.
Reference: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المصاعد والسلالم المتحركة'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — المصاعد والسلالم المتحركة — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-MECH-008 (السلالم المتحركة) وSOP-MIN-MECH-009 (المصاعد)، ومعيارا EN 81 وEN 115.', 'SOPs SOP-MIN-MECH-008 (escalators) and SOP-MIN-MECH-009 (elevators), and EN 81 and EN 115.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• حركة سلسة دون اهتزاز أو صوت أو رائحة غير طبيعية
• دقة الوقوف عند الطوابق ضمن حدود المصنّع ولا خطر تعثر
• الأبواب تُفتح وتُغلق بسلاسة وحساساتها فعالة، ولا حركة والباب مفتوح
• توافق سرعة الدرابزين مع الدرج دون انزلاق أو توقف
• الدرج والمشط سليمان والخلوص ضمن الحدود
• إضاءة الكابينة والطوارئ وبطاريتها تعمل
• جميع وسائل الأمان تعمل دون تجاوز أو توصيل مؤقت
المرجع: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Smooth running with no abnormal vibration, noise or smell
• Floor levelling within manufacturer limits, no trip hazard
• Doors open and close smoothly with working sensors, no movement with a door open
• Handrail speed matches the steps with no slip or stop
• Steps and comb intact, clearances within limits
• Car and emergency lighting and battery work
• All safety devices work with no bypass
Reference: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'تشغيل تجريبي كامل', 'Full test run', 'رحلة كاملة صعوداً وهبوطاً: لا اهتزاز ولا صوت غير طبيعي، والوقوف دقيق.
المرجع: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 'A full run up and down: no abnormal vibration or noise, accurate stopping.
Reference: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 10, false, 3),
    ('A4', 'اختبار الأبواب والحساسات أو الدرابزين', 'Doors and sensors, or handrail', 'اعترض الباب بيدك: يرتد فوراً. في السلم: الدرابزين متزامن مع الدرج.
المرجع: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 'Block the door with your hand: it reopens at once. Escalator: handrail in step with the treads.
Reference: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 10, false, 4),
    ('A5', 'زر الطوارئ والإنتركم', 'Emergency stop and intercom', 'زر الطوارئ يوقف الحركة، والإنتركم يصل إلى غرفة التحكم.
المرجع: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 'The emergency stop halts it and the intercom reaches the control room.
Reference: SOP-MIN-MECH-008 / SOP-MIN-MECH-009', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'وحدات التكييف المنفصلة'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — وحدات التكييف المنفصلة — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-HVAC-001 (الوحدات المنفصلة) وSOP-MIN-HVAC-002 (وحدات الكاسيت). وسيط التبريد R410A.', 'SOPs SOP-MIN-HVAC-001 (split units) and SOP-MIN-HVAC-002 (cassette units). Refrigerant R410A.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
فصل التغذية وإقفالها، وفني معتمد للتعامل مع وسيط التبريد، وسلم أو سقالة آمنة للوحدات المرتفعة.
المرجع: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate and lock the supply, a certified technician for refrigerant, a safe ladder or scaffold for high units.
Reference: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 25, true, 1),
    ('D2', 'تنظيف الفلاتر والملفات', 'Filters and coils cleaned', 'الفلاتر مغسولة وجافة، والملف الداخلي والخارجي نظيفان دون انسداد بين الزعانف.
المرجع: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 'Filters washed and dry, indoor and outdoor coils clean with no blocked fins.
Reference: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 12, false, 2),
    ('D3', 'تنظيف صينية وخط التصريف', 'Drain tray and line cleaned', 'الصينية نظيفة وخط التصريف مفتوح، صب ماء والتأكد من خروجه.
المرجع: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 'Tray clean and drain line clear; pour water and see it run out.
Reference: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 12, false, 3),
    ('D4', 'قياس ضغوط وسيط التبريد والتيار', 'Refrigerant pressures and current measured', 'قراءة ضغط السحب والطرد بالمانيفولد، وتيار الضاغط بالكلّاب، وتسجيلها.
المرجع: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 'Suction and discharge pressure read on the manifold, compressor current with a clamp meter, recorded.
Reference: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'وحدات التكييف المنفصلة'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — وحدات التكييف المنفصلة — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-HVAC-001 (الوحدات المنفصلة) وSOP-MIN-HVAC-002 (وحدات الكاسيت). وسيط التبريد R410A.', 'SOPs SOP-MIN-HVAC-001 (split units) and SOP-MIN-HVAC-002 (cassette units). Refrigerant R410A.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• فرق حرارة الهواء بين الدخول والخروج 8–14°م
• ضغط السحب R410A ‏7–11 بار
• ضغط الطرد R410A ‏22–31 بار
• تيار التشغيل ضمن ±10% من لوحة البيانات (RLA/FLA)
• مستوى الضوضاء 35–50 ديسيبل
• كفاءة التبريد الفعلية ≥ 90% من التصميمية
• تسريب ماء المكثف: صفر
المرجع: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Air temperature difference 8–14 °C
• R410A suction pressure 7–11 bar
• R410A discharge pressure 22–31 bar
• Running current within ±10% of nameplate (RLA/FLA)
• Noise 35–50 dB(A)
• Actual cooling ≥ 90% of design
• Condensate leaks: zero
Reference: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'فرق حرارة الهواء', 'Air temperature difference', 'بعد 15 دقيقة تشغيل: قِس حرارة الهواء الداخل والخارج. الفرق 8–14°م.
المرجع: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 'After 15 minutes running: measure air in and out. Difference 8–14 °C.
Reference: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 10, false, 3),
    ('A4', 'الضغوط والتيار ضمن الحدود', 'Pressures and current within limits', 'السحب 7–11 بار والطرد 22–31 بار، والتيار ضمن ±10% من لوحة البيانات.
المرجع: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 'Suction 7–11 bar, discharge 22–31 bar, current within ±10% of nameplate.
Reference: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 10, false, 4),
    ('A5', 'لا تسريب ماء ولا صوت غير طبيعي', 'No water leaks or abnormal noise', 'لا قطرات من الوحدة الداخلية، والصوت 35–50 ديسيبل.
المرجع: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 'No drips from the indoor unit, noise 35–50 dB(A).
Reference: SOP-MIN-HVAC-001 / SOP-MIN-HVAC-002', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الأبواب والنوافذ'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — الأبواب والنوافذ — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-MECH-007 (الشتر والأبواب الأوتوماتيكية) لما فيه محرك، وتوصيات المصنّع للأبواب والنوافذ العادية.', 'SOP SOP-MIN-MECH-007 (shutters and automatic doors) for motorised doors, and manufacturer guidance for ordinary doors and windows.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
فصل تغذية المحرك وإقفالها، وتثبيت الشتر ميكانيكياً قبل العمل تحته، وحواجز حول مسار الباب.
المرجع: SOP-MIN-MECH-007', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate and lock the motor supply, secure the shutter mechanically before working under it, barriers around the door''s path.
Reference: SOP-MIN-MECH-007', 25, true, 1),
    ('D2', 'تشحيم المجاري والمفصلات', 'Tracks and hinges lubricated', 'تشحيم المجاري والسلاسل والمفصلات بالمادة الموصى بها، وإزالة الزائد.
المرجع: SOP-MIN-MECH-007', 'Tracks, chains and hinges greased with the recommended product, excess wiped.
Reference: SOP-MIN-MECH-007', 12, false, 2),
    ('D3', 'فحص المحرك ولوحة التحكم', 'Motor and control panel checked', 'شد الوصلات، وفحص المحرك وحدود الفتح والإغلاق (Limit switches).
المرجع: SOP-MIN-MECH-007', 'Terminals tightened, motor and open/close limit switches checked.
Reference: SOP-MIN-MECH-007', 12, false, 3),
    ('D4', 'فحص الفوتوسل وحافة الأمان', 'Photocell and safety edge checked', 'الفوتوسل نظيف ومحاذٍ، وحافة الأمان (Safety edge) سليمة.
المرجع: SOP-MIN-MECH-007', 'Photocell clean and aligned, safety edge intact.
Reference: SOP-MIN-MECH-007', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الأبواب والنوافذ'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — الأبواب والنوافذ — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-MECH-007 (الشتر والأبواب الأوتوماتيكية) لما فيه محرك، وتوصيات المصنّع للأبواب والنوافذ العادية.', 'SOP SOP-MIN-MECH-007 (shutters and automatic doors) for motorised doors, and manufacturer guidance for ordinary doors and windows.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• حركة الباب صعوداً وهبوطاً متصلة دون توقف أو اهتزاز
• زمن الفتح والغلق ضمن مدى المصنّع ±5%
• انحراف السكك الجانبية لا يتجاوز 2 مم على طولها
• التوقف الطارئ خلال أقل من ثانية من الضغط على الزر
• حافة الأمان توقف الباب وترده فور ملامسة أي عائق
• الضوضاء لا تتجاوز 75 ديسيبل على بعد متر
المرجع: SOP-MIN-MECH-007', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Door moves up and down continuously without stopping or shaking
• Open/close time within the manufacturer''s range ±5%
• Side rails out of line by no more than 2 mm over their length
• Emergency stop in under a second from pressing the button
• Safety edge stops and reverses the door on touching an obstacle
• Noise no more than 75 dB at 1 m
Reference: SOP-MIN-MECH-007', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'فتح وإغلاق كامل', 'Full open and close', 'شغّل الباب دورة كاملة: حركة متصلة دون اهتزاز، ويقف عند الحدين.
المرجع: SOP-MIN-MECH-007', 'Run a full cycle: continuous movement without shaking, stops at both limits.
Reference: SOP-MIN-MECH-007', 10, false, 3),
    ('A4', 'اختبار حافة الأمان والفوتوسل', 'Safety edge and photocell test', 'اعترض الباب بعائق: يتوقف ويرتد فوراً.
المرجع: SOP-MIN-MECH-007', 'Put an obstacle in the way: it stops and reverses at once.
Reference: SOP-MIN-MECH-007', 10, false, 4),
    ('A5', 'زر التوقف الطارئ والريموت', 'Emergency stop and remote', 'زر الطوارئ يوقف الباب خلال أقل من ثانية، والريموت يستجيب بسرعة.
المرجع: SOP-MIN-MECH-007', 'The emergency button stops it in under a second, and the remote responds quickly.
Reference: SOP-MIN-MECH-007', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الخيام'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — الخيام — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-CIVL-002 (الخيام). القماش مقاوم للحريق والهيكل مقاوم للرياح.', 'SOP SOP-MIN-CIVL-002 (tents): fire-resistant fabric and a wind-resistant frame.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
حزام أمان وسلم أو سقالة معتمدة للعمل على السقف، ولا لحام أو قطع داخل الخيمة دون تصريح أعمال ساخنة وطفاية.
المرجع: SOP-MIN-CIVL-002', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Harness and an approved ladder or scaffold for roof work, no welding or cutting inside a tent without a hot-work permit and an extinguisher.
Reference: SOP-MIN-CIVL-002', 25, true, 1),
    ('D2', 'فحص القماش ولحاماته', 'Fabric and its welds checked', 'لا ثقوب أو تمزقات، واللحامات الحرارية سليمة دون تسريب.
المرجع: SOP-MIN-CIVL-002', 'No holes or tears, heat welds intact with no leaks.
Reference: SOP-MIN-CIVL-002', 12, false, 2),
    ('D3', 'شد القماش وتثبيت الهيكل', 'Fabric tension and frame fixing', 'شد قماش السقف وتثبيت الأعمدة والبراغي، والأعمدة رأسية.
المرجع: SOP-MIN-CIVL-002', 'Roof fabric tensioned, columns and bolts secured, columns plumb.
Reference: SOP-MIN-CIVL-002', 12, false, 3),
    ('D4', 'تثبيت القواطع والستائر', 'Partitions and curtains secured', 'ماسورة حديد في الجيوب السفلية مع أحزمة لتثبيت القواطع.
المرجع: SOP-MIN-CIVL-002', 'Iron bar in the bottom pockets with straps to hold the partitions.
Reference: SOP-MIN-CIVL-002', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الخيام'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — الخيام — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-CIVL-002 (الخيام). القماش مقاوم للحريق والهيكل مقاوم للرياح.', 'SOP SOP-MIN-CIVL-002 (tents): fire-resistant fabric and a wind-resistant frame.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• مقاومة القماش للحريق: انتشار اللهب صفر
• لا ترخيم في قماش السقف أكثر من 2 سم لكل 3 م
• رأسية أعمدة الهيكل: لا يزيد الميل عن 5 مم لكل 3 م
• لحامات القماش والرقع حرارية مع اختبار تسريب ماء
• الهيكل يتحمل رياحاً حتى 120 كم/س
• القماش نظيف دون ثقوب أو قطع (0%)
• الألواح الجبسية والأسمنتية مقاومة للحريق وتأثرها بالرطوبة خفيف
المرجع: SOP-MIN-CIVL-002', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Fabric fire resistance: zero flame spread
• Roof fabric sag no more than 2 cm per 3 m
• Columns plumb within 5 mm per 3 m
• Fabric welds and patches heat-welded and water-tested
• Frame withstands wind up to 120 km/h
• Fabric clean with no holes or cuts (0%)
• Gypsum and cement boards fire-rated, little affected by moisture
Reference: SOP-MIN-CIVL-002', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'القماش مشدود دون ترخيم', 'Fabric tight with no sag', 'انظر للسقف من الداخل: لا ترخيم ظاهر ولا تجمع للماء.
المرجع: SOP-MIN-CIVL-002', 'Look at the roof from inside: no visible sag or pooling.
Reference: SOP-MIN-CIVL-002', 10, false, 3),
    ('A4', 'الأعمدة رأسية والبراغي مشدودة', 'Columns plumb and bolts tight', 'استخدم ميزان الماء على عمودين أو ثلاثة: الميل أقل من 5 مم لكل 3 م.
المرجع: SOP-MIN-CIVL-002', 'Put a level on two or three columns: within 5 mm per 3 m.
Reference: SOP-MIN-CIVL-002', 10, false, 4),
    ('A5', 'الأبواب تُغلق والقماش سليم', 'Doors close and fabric intact', 'أبواب الخيمة الداخلية والخارجية تُغلق، ولا ثقوب أو أطراف مفكوكة.
المرجع: SOP-MIN-CIVL-002', 'Inner and outer tent doors close, no holes or loose edges.
Reference: SOP-MIN-CIVL-002', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الأسوار والممرات'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — الأسوار والممرات — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-CIVL-001 (الأسوار والممرات والإنترلوك)، والمواصفة SASO/ASTM C936 لبلاط الإنترلوك.', 'SOP SOP-MIN-CIVL-001 (fences, walkways and interlock), and SASO/ASTM C936 for interlock pavers.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
عزل منطقة العمل وتوفير ممر بديل آمن للحجاج، ومعدات الوقاية عند القص والدك.
المرجع: SOP-MIN-CIVL-001', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Fence off the work area and give pilgrims a safe alternative path, PPE for cutting and compacting.
Reference: SOP-MIN-CIVL-001', 25, true, 1),
    ('D2', 'تحديد الهبوط وتسوية الرمل', 'Settlement found and sand levelled', 'تحديد الأماكن الهابطة، وفك البلاط، وتوريد الرمل النظيف وتسويته.
المرجع: SOP-MIN-CIVL-001', 'Settled spots found, pavers lifted, clean sand supplied and levelled.
Reference: SOP-MIN-CIVL-001', 12, false, 2),
    ('D3', 'الدك والتركيب بالمنسوب', 'Compacting and laying to level', 'رش الماء والدك، ثم تركيب الإنترلوك على المنسوب وبنفس النمط.
المرجع: SOP-MIN-CIVL-001', 'Water sprayed and compacted, interlock relaid to level in the same pattern.
Reference: SOP-MIN-CIVL-001', 12, false, 3),
    ('D4', 'صيانة الأسوار والأبواب', 'Fences and gates maintained', 'الأسوار مستقيمة ومثبتة، والأبواب تُفتح وتُغلق، والعلامات الإرشادية في مكانها.
المرجع: SOP-MIN-CIVL-001', 'Fences straight and secured, gates open and close, signs in place.
Reference: SOP-MIN-CIVL-001', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الأسوار والممرات'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — الأسوار والممرات — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-CIVL-001 (الأسوار والممرات والإنترلوك)، والمواصفة SASO/ASTM C936 لبلاط الإنترلوك.', 'SOP SOP-MIN-CIVL-001 (fences, walkways and interlock), and SASO/ASTM C936 for interlock pavers.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• الأسوار رأسية: لا يزيد الميل عن 0.5 سم لكل 3 م
• الممرات مستوية دون هبوط أو بروز يسبب التعثر
• دك التربة مطابق للمواصفات
• الأبواب الداخلية والخارجية للمخيم تُغلق
• الممرات نظيفة دون مخلفات
المرجع: SOP-MIN-CIVL-001', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Fences plumb within 0.5 cm per 3 m
• Walkways level with no dips or lips that trip
• Soil compaction to specification
• Camp inner and outer gates close
• Walkways clean with no debris
Reference: SOP-MIN-CIVL-001', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'استواء الممر', 'Walkway level', 'امشِ على الجزء المصلح وضع مسطرة 3 م: لا هبوط أو بروز.
المرجع: SOP-MIN-CIVL-001', 'Walk on the repaired part and lay a 3 m straightedge: no dips or lips.
Reference: SOP-MIN-CIVL-001', 10, false, 3),
    ('A4', 'استقامة السور', 'Fence straight', 'ميزان على السور: الميل لا يزيد عن 0.5 سم لكل 3 م.
المرجع: SOP-MIN-CIVL-001', 'A level on the fence: within 0.5 cm per 3 m.
Reference: SOP-MIN-CIVL-001', 10, false, 4),
    ('A5', 'الأبواب والعلامات', 'Gates and signs', 'أبواب المخيم تُغلق، والعلامات الإرشادية أعيدت.
المرجع: SOP-MIN-CIVL-001', 'Camp gates close and signs are back.
Reference: SOP-MIN-CIVL-001', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الجدران الاستنادية'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — الجدران الاستنادية — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-CIVL-003 (الجدران الاستنادية) وكود البناء السعودي SBC 304.', 'SOP SOP-MIN-CIVL-003 (retaining walls) and the Saudi Building Code SBC 304.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
عزل المنطقة أسفل الجدار، وعدم العمل أسفل جدار به علامات عدم اتزان قبل تقييم إنشائي.
المرجع: SOP-MIN-CIVL-003', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Fence off the area below the wall, no work under a wall showing signs of instability until it has been assessed structurally.
Reference: SOP-MIN-CIVL-003', 25, true, 1),
    ('D2', 'رصد الحالة الإنشائية', 'Structural condition surveyed', 'علامات انزلاق أو انقلاب أو هبوط، وقياس الإزاحة الجانبية.
المرجع: SOP-MIN-CIVL-003', 'Signs of sliding, overturning or settlement, lateral movement measured.
Reference: SOP-MIN-CIVL-003', 12, false, 2),
    ('D3', 'معالجة الشروخ حسب عرضها', 'Cracks treated by width', 'أقل من 2 مم: معالجة سطحية. 2–3 مم: حقن إيبوكسي. أكثر من 3 مم: دراسة إنشائية.
المرجع: SOP-MIN-CIVL-003', 'Under 2 mm: surface treatment. 2–3 mm: epoxy injection. Over 3 mm: structural study.
Reference: SOP-MIN-CIVL-003', 12, false, 3),
    ('D4', 'معالجة التعشيش والتسليح المكشوف', 'Spalling and exposed rebar treated', 'إزالة الخرسانة الضعيفة، وتنظيف الحديد من الصدأ ومعالجته، والترميم بمواد معتمدة.
المرجع: SOP-MIN-CIVL-003', 'Weak concrete removed, rebar cleaned of rust and treated, repaired with approved materials.
Reference: SOP-MIN-CIVL-003', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الجدران الاستنادية'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — الجدران الاستنادية — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-CIVL-003 (الجدران الاستنادية) وكود البناء السعودي SBC 304.', 'SOP SOP-MIN-CIVL-003 (retaining walls) and the Saudi Building Code SBC 304.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• لا علامات عدم اتزان، والإزاحة الجانبية ضمن المسموح (4 سم كحد أقصى)
• الشروخ أقل من 2 مم معالجة، و2–3 مم محقونة، وأكبر من 3 مم لها دراسة
• التعشيش أقل من 2% من المساحة ومعالج بمواد معتمدة
• التسليح المكشوف منظف ومعالج ضد الصدأ
المرجع: SOP-MIN-CIVL-003', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• No signs of instability, lateral movement within the limit (4 cm max)
• Cracks under 2 mm treated, 2–3 mm injected, over 3 mm studied
• Spalling under 2% of area and repaired with approved materials
• Exposed rebar cleaned and rust-treated
Reference: SOP-MIN-CIVL-003', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'الشروخ معالجة', 'Cracks treated', 'كل شرخ مسجل عولج حسب عرضه، ولا شروخ جديدة.
المرجع: SOP-MIN-CIVL-003', 'Every recorded crack treated by width, no new cracks.
Reference: SOP-MIN-CIVL-003', 10, false, 3),
    ('A4', 'الترميم متماسك', 'Repairs sound', 'اطرق على الترميم: لا صوت أجوف ولا تفتت.
المرجع: SOP-MIN-CIVL-003', 'Tap the repair: no hollow sound or crumbling.
Reference: SOP-MIN-CIVL-003', 10, false, 4),
    ('A5', 'لا علامات حركة', 'No signs of movement', 'لا ميل أو هبوط جديد مقارنة بالقياس السابق.
المرجع: SOP-MIN-CIVL-003', 'No new lean or settlement compared with the last measurement.
Reference: SOP-MIN-CIVL-003', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'خزانات الكيروسين'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — خزانات الكيروسين — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-MECH-001 (خزان الكيروسين) وSOP-MIN-FIRE-002 (لوحة إنذار الكيروسين)، ومعيار NFPA 30.', 'SOPs SOP-MIN-MECH-001 (kerosene tank) and SOP-MIN-FIRE-002 (kerosene alarm panel), and NFPA 30.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
منع اللهب والشرر والهواتف قرب الخزان، وطفاية مناسبة، وتصريح أعمال ساخنة لأي لحام، وتفريغ الخزان وتهويته قبل العمل داخله.
المرجع: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
No flames, sparks or phones near the tank, a suitable extinguisher, a hot-work permit for any welding, and the tank emptied and ventilated before anyone works inside.
Reference: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 25, true, 1),
    ('D2', 'فحص جسم الخزان واللحامات', 'Tank body and welds checked', 'لا صدأ أو تسريب، واللحامات مستمرة، والطلاء الواقي سليم.
المرجع: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 'No rust or leaks, continuous welds, protective coating intact.
Reference: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 12, false, 2),
    ('D3', 'فحص فتحات التهوية والتعبئة والتصريف', 'Vent, fill and drain openings checked', 'فتحة التهوية مفتوحة، وغطاء التعبئة محكم، ومحبس التصريف مغلق دون تسريب.
المرجع: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 'Vent clear, fill cap tight, drain valve closed with no leak.
Reference: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 12, false, 3),
    ('D4', 'فحص لوحة إنذار الكيروسين', 'Kerosene alarm panel checked', 'لمبات اللوحة والإنذار تعمل، وحساسات الكيروسين في أماكنها، ولا تجاوز للحماية.
المرجع: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 'Panel lamps and alarm work, kerosene sensors in place, no protection bypassed.
Reference: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'خزانات الكيروسين'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — خزانات الكيروسين — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-MECH-001 (خزان الكيروسين) وSOP-MIN-FIRE-002 (لوحة إنذار الكيروسين)، ومعيار NFPA 30.', 'SOPs SOP-MIN-MECH-001 (kerosene tank) and SOP-MIN-FIRE-002 (kerosene alarm panel), and NFPA 30.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• لا تسريب في اختبار التسريب والضغط
• سمك ألواح الصاج 5 مم لجميع الألواح
• لحامات مستمرة لجميع الأجزاء
• فتحة التهوية 1¼ بوصة، وفتحة التعبئة بغطاء 3 بوصات
• الطلاء الواقي مقاوم للكيروسين والعوامل الجوية داخلياً وخارجياً
• جسم الخزان موصول بشبكة التأريض
• لوحة الإنذار: لا تجاوز للحماية ولا توصيل عشوائي
المرجع: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• No leak in the leak and pressure test
• Steel plate 5 mm on all plates
• Continuous welds on all parts
• Vent 1¼", fill nozzle with a 3" cap
• Coating resists kerosene and weather inside and out
• Tank body bonded to the earthing grid
• Alarm panel: no protection bypassed and no random wiring
Reference: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'لا تسريب', 'No leaks', 'افحص حول الخزان والوصلات والمحابس: لا بقع أو رائحة كيروسين.
المرجع: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 'Check around the tank, joints and valves: no stains or kerosene smell.
Reference: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 10, false, 3),
    ('A4', 'اختبار إنذار الكيروسين', 'Kerosene alarm test', 'اختبر حساساً: يعمل الإنذار في اللوحة وتُفصل المواقد.
المرجع: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 'Test a sensor: the panel alarms and the stoves cut off.
Reference: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 10, false, 4),
    ('A5', 'التأريض موصول', 'Earth connected', 'سلك التأريض مثبت بجسم الخزان وبالشبكة.
المرجع: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 'Earth lead fixed to the tank body and the grid.
Reference: SOP-MIN-MECH-001 / SOP-MIN-FIRE-002', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المواقد'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — المواقد — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-MECH-003 (الموقد) وSOP-MIN-MECH-004 (لوحة تحكم الموقد) في مطابخ المخيمات.', 'SOPs SOP-MIN-MECH-003 (stove) and SOP-MIN-MECH-004 (stove control panel) in camp kitchens.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
إطفاء المواقد وإغلاق محبس الكيروسين وتبريد الموقد قبل العمل، وفصل تغذية لوحة التحكم، وطفاية في المطبخ.
المرجع: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Stoves off, kerosene valve closed and the stove cooled before work, control panel supply isolated, an extinguisher in the kitchen.
Reference: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 25, true, 1),
    ('D2', 'فحص لمبات البيان ولوحة التحكم', 'Indicator lamps and control panel', 'كل لمبات البيان تعمل، وتغيير التالف منها.
المرجع: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 'Every indicator lamp works, faulty ones replaced.
Reference: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 12, false, 2),
    ('D3', 'فحص أجهزة إنذار الحريق والحساسات', 'Fire alarm devices and sensors', 'أجهزة إنذار الحريق والحساسات موجودة في أماكنها وموصولة بالصندوق الأسود.
المرجع: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 'Fire alarm devices and sensors present and connected to the black box.
Reference: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 12, false, 3),
    ('D4', 'فحص الموقد والتسريب', 'Stove and leaks', 'جسم الموقد سليم، وفتحات التهوية مفتوحة، ولا تسريب كيروسين.
المرجع: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 'Stove body sound, vents open, no kerosene leak.
Reference: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المواقد'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — المواقد — الإصدار 1', true, g.id, n.id, 'إجراءا التشغيل الموحدان SOP-MIN-MECH-003 (الموقد) وSOP-MIN-MECH-004 (لوحة تحكم الموقد) في مطابخ المخيمات.', 'SOPs SOP-MIN-MECH-003 (stove) and SOP-MIN-MECH-004 (stove control panel) in camp kitchens.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• مفاتيح المواقد: استجابة الموقد لكل مفتاح
• مفاتيح التشغيل والإيقاف: استجابة سليمة
• تجاوز أنظمة الحماية: صفر
• حساس الحرارة: الحماية تعمل عند تجاوز 250°م
• توصيل أسلاك عشوائي: صفر
• الموقد ستانلس ستيل مقاوم للحرارة والتآكل مع فتحات تهوية
• تسريب الكيروسين: صفر
المرجع: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Burner switches: the stove responds to each
• On/off switches respond correctly
• Protection bypassed: zero
• Thermostat: protection trips above 250 °C
• Random wiring: zero
• Stove stainless steel, heat and corrosion resistant, with vents
• Kerosene leaks: zero
Reference: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'تشغيل تجريبي لكل موقد', 'Each burner test-run', 'شغّل كل موقد من مفتاحه: يستجيب ويشتعل بانتظام.
المرجع: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 'Light each burner from its switch: it responds and burns evenly.
Reference: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 10, false, 3),
    ('A4', 'اختبار الإطفاء عند الإنذار', 'Cut-off on alarm', 'شغّل اختبار الإنذار: تنطفئ المواقد.
المرجع: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 'Trigger an alarm test: the stoves go out.
Reference: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 10, false, 4),
    ('A5', 'لا تسريب ولا تجاوز', 'No leaks or bypass', 'لا رائحة كيروسين، ولا حماية متجاوزة في اللوحة.
المرجع: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 'No kerosene smell, no protection bypassed in the panel.
Reference: SOP-MIN-MECH-003 / SOP-MIN-MECH-004', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'مراوح الشفط'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — مراوح الشفط — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-MECH-005 (مراوح الشفط) ومعيار ISO 10816 للاهتزاز.', 'SOP SOP-MIN-MECH-005 (exhaust fans) and ISO 10816 for vibration.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
فصل التغذية وإقفالها، والانتظار حتى تتوقف المروحة تماماً، وحماية العمل على ارتفاع.
المرجع: SOP-MIN-MECH-005', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate and lock the supply, wait for the fan to stop completely, protection for work at height.
Reference: SOP-MIN-MECH-005', 25, true, 1),
    ('D2', 'تنظيف الريش والمجاري', 'Blades and ducts cleaned', 'إزالة تراكمات الدهون والغبار من الريش والمجاري.
المرجع: SOP-MIN-MECH-005', 'Grease and dust build-up removed from blades and ducts.
Reference: SOP-MIN-MECH-005', 12, false, 2),
    ('D3', 'فحص السيور والمحامل', 'Belts and bearings checked', 'السيور مشدودة دون تشقق، والمحامل مشحمة دون صوت.
المرجع: SOP-MIN-MECH-005', 'Belts tensioned with no cracks, bearings greased and quiet.
Reference: SOP-MIN-MECH-005', 12, false, 3),
    ('D4', 'قياس عزل المحرك', 'Motor insulation measured', 'مقاومة عزل المحرك لا تقل عن 1 ميجا أوم.
المرجع: SOP-MIN-MECH-005', 'Motor insulation at least 1 MΩ.
Reference: SOP-MIN-MECH-005', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'مراوح الشفط'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — مراوح الشفط — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-MECH-005 (مراوح الشفط) ومعيار ISO 10816 للاهتزاز.', 'SOP SOP-MIN-MECH-005 (exhaust fans) and ISO 10816 for vibration.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• الاهتزاز ضمن حدود المصنّع (ISO 10816)
• الضوضاء لا تتجاوز 85 ديسيبل على بعد متر
• سرعة الدوران ضمن ±5% من التصميم
• عزل المحرك ≥ 1 ميجا أوم
• السيور والمحامل خالية من التآكل
• الريش والمجاري خالية من الدهون والغبار
• تدفق الهواء ضمن التصميم
المرجع: SOP-MIN-MECH-005', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Vibration within manufacturer limits (ISO 10816)
• Noise no more than 85 dB at 1 m
• Speed within ±5% of design
• Motor insulation ≥ 1 MΩ
• Belts and bearings free of wear
• Blades and ducts free of grease and dust
• Airflow as designed
Reference: SOP-MIN-MECH-005', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'تشغيل دون اهتزاز', 'Runs without vibration', 'شغّل المروحة: لا اهتزاز أو صوت غير طبيعي.
المرجع: SOP-MIN-MECH-005', 'Run the fan: no abnormal vibration or noise.
Reference: SOP-MIN-MECH-005', 10, false, 3),
    ('A4', 'الشفط فعال', 'Extraction effective', 'ورقة أو شريط عند فتحة الشفط ينجذب بوضوح.
المرجع: SOP-MIN-MECH-005', 'A strip of paper at the grille is clearly drawn in.
Reference: SOP-MIN-MECH-005', 10, false, 4),
    ('A5', 'الحمايات في مكانها', 'Guards in place', 'شبكة الحماية والأغطية مثبتة.
المرجع: SOP-MIN-MECH-005', 'Guard mesh and covers fixed.
Reference: SOP-MIN-MECH-005', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'غرف التبريد والتجميد'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — غرف التبريد والتجميد — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-MECH-006 (غرف التبريد والتجميد). سلامة الغذاء: لا تُترك الغرفة دون تبريد أكثر من اللازم.', 'SOP SOP-MIN-MECH-006 (cold rooms and freezers). Food safety: don''t leave the room without cooling for longer than needed.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
فصل التغذية وإقفالها، وفني معتمد لوسيط التبريد، وزر طوارئ يعمل من داخل الغرفة، والتنسيق لنقل المواد الغذائية.
المرجع: SOP-MIN-MECH-006', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate and lock the supply, a certified refrigerant technician, a working emergency release inside the room, and agree moving the food first.
Reference: SOP-MIN-MECH-006', 25, true, 1),
    ('D2', 'تنظيف الوحدات الداخلية والخارجية', 'Indoor and outdoor units cleaned', 'الملفات والمراوح نظيفة، وخط التصريف مفتوح.
المرجع: SOP-MIN-MECH-006', 'Coils and fans clean, drain line clear.
Reference: SOP-MIN-MECH-006', 12, false, 2),
    ('D3', 'فحص الضاغط ووسيط التبريد', 'Compressor and refrigerant', 'قياس أمبير الضاغط وكمية الفريون مطابقة لبيانات الوحدة (Nameplate).
المرجع: SOP-MIN-MECH-006', 'Compressor amps and refrigerant charge match the nameplate.
Reference: SOP-MIN-MECH-006', 12, false, 3),
    ('D4', 'فحص خطوط الصرف والسخانات', 'Drain lines and heaters', 'خط الصرف سليم دون انسداد، وسخانات إذابة الثلج تعمل.
المرجع: SOP-MIN-MECH-006', 'Drain line sound and clear, defrost heaters work.
Reference: SOP-MIN-MECH-006', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'غرف التبريد والتجميد'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — غرف التبريد والتجميد — الإصدار 1', true, g.id, n.id, 'إجراء التشغيل الموحد SOP-MIN-MECH-006 (غرف التبريد والتجميد). سلامة الغذاء: لا تُترك الغرفة دون تبريد أكثر من اللازم.', 'SOP SOP-MIN-MECH-006 (cold rooms and freezers). Food safety: don''t leave the room without cooling for longer than needed.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• حرارة غرفة التبريد 4°م (±2)
• حرارة غرفة التجميد −18°م
• الرطوبة النسبية 50–80% حسب المخزون
• استعادة الحرارة بعد فتح الباب خلال 15 دقيقة
• فرق ضغط الشفط ضمن ±10% من قيمة المصنّع
المرجع: SOP-MIN-MECH-006', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Cold room at 4 °C (±2)
• Freezer at −18 °C
• Relative humidity 50–80% depending on stock
• Temperature recovered within 15 minutes of opening the door
• Suction pressure within ±10% of the manufacturer''s value
Reference: SOP-MIN-MECH-006', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'الحرارة المطلوبة', 'Set temperature reached', 'اقرأ الحرارة بعد التشغيل: التبريد 4°م والتجميد −18°م.
المرجع: SOP-MIN-MECH-006', 'Read the temperature after running: 4 °C for chilled, −18 °C for frozen.
Reference: SOP-MIN-MECH-006', 10, false, 3),
    ('A4', 'استعادة الحرارة بعد الفتح', 'Recovery after opening', 'افتح الباب دقيقة ثم أغلقه: تعود الحرارة خلال 15 دقيقة.
المرجع: SOP-MIN-MECH-006', 'Open the door for a minute then close it: back to temperature within 15 minutes.
Reference: SOP-MIN-MECH-006', 10, false, 4),
    ('A5', 'الباب وزر الطوارئ', 'Door and emergency release', 'الباب يُحكم الإغلاق، والجوان سليم، وزر الطوارئ الداخلي يعمل.
المرجع: SOP-MIN-MECH-006', 'Door seals, gasket intact, inside emergency release works.
Reference: SOP-MIN-MECH-006', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المبردات (التشلرات)'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — المبردات (التشلرات) — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من الممارسات العالمية (ASHRAE 15 وASHRAE 180) وتوصيات المصنّع.', 'No SOP for this group; items follow global practice (ASHRAE 15 and ASHRAE 180) and manufacturer guidance.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
عزل اللوحة وإقفالها، وفني معتمد لوسيط التبريد، وعدم فتح دائرة مضغوطة قبل استرجاع الوسيط.
المرجع: ASHRAE 15 / توصيات المصنّع', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate and lock the panel, a certified refrigerant technician, never open a pressurised circuit before recovering refrigerant.
Reference: ASHRAE 15 / توصيات المصنّع', 25, true, 1),
    ('D2', 'قراءات التشغيل قبل الصيانة', 'Running readings before maintenance', 'تسجيل ضغوط السحب والطرد، وحرارة الماء الداخل والخارج، وتيار الضواغط.
المرجع: ASHRAE 15 / توصيات المصنّع', 'Suction and discharge pressures, water in and out temperatures and compressor currents recorded.
Reference: ASHRAE 15 / توصيات المصنّع', 12, false, 2),
    ('D3', 'تنظيف المكثفات وفحص الزيت', 'Condensers cleaned, oil checked', 'ملفات المكثف نظيفة، ومستوى ولون زيت الضاغط سليمان.
المرجع: ASHRAE 15 / توصيات المصنّع', 'Condenser coils clean, compressor oil level and colour right.
Reference: ASHRAE 15 / توصيات المصنّع', 12, false, 3),
    ('D4', 'فحص التسريب', 'Leak check', 'فحص وصلات وسيط التبريد بجهاز كشف التسريب.
المرجع: ASHRAE 15 / توصيات المصنّع', 'Refrigerant joints checked with a leak detector.
Reference: ASHRAE 15 / توصيات المصنّع', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المبردات (التشلرات)'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — المبردات (التشلرات) — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من الممارسات العالمية (ASHRAE 15 وASHRAE 180) وتوصيات المصنّع.', 'No SOP for this group; items follow global practice (ASHRAE 15 and ASHRAE 180) and manufacturer guidance.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• فرق حرارة الماء المبرد بين الدخول والخروج قرابة 5–7°م أو حسب التصميم
• الضغوط والتيارات ضمن حدود المصنّع
• لا تسريب لوسيط التبريد
• لا إنذارات في لوحة التشلر
المرجع: ASHRAE 15 / توصيات المصنّع', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Chilled water ΔT about 5–7 °C or as designed
• Pressures and currents within manufacturer limits
• No refrigerant leak
• No alarms on the chiller panel
Reference: ASHRAE 15 / توصيات المصنّع', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'فرق حرارة الماء المبرد', 'Chilled water ΔT', 'قِس حرارة الماء الداخل والخارج: الفرق ضمن التصميم.
المرجع: ASHRAE 15 / توصيات المصنّع', 'Measure water in and out: ΔT as designed.
Reference: ASHRAE 15 / توصيات المصنّع', 10, false, 3),
    ('A4', 'لا إنذارات', 'No alarms', 'شاشة التشلر دون إنذارات بعد ساعة تشغيل.
المرجع: ASHRAE 15 / توصيات المصنّع', 'Chiller screen free of alarms after an hour running.
Reference: ASHRAE 15 / توصيات المصنّع', 10, false, 4),
    ('A5', 'القراءات مسجلة', 'Readings recorded', 'قراءات ما بعد الصيانة مسجلة بجانب قراءات ما قبلها.
المرجع: ASHRAE 15 / توصيات المصنّع', 'After-maintenance readings recorded next to the before readings.
Reference: ASHRAE 15 / توصيات المصنّع', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'وحدات مناولة الهواء'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — وحدات مناولة الهواء — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من ASHRAE 62.1 (جودة الهواء) وASHRAE 180 (صيانة أنظمة التكييف).', 'No SOP for this group; items follow ASHRAE 62.1 (air quality) and ASHRAE 180 (HVAC maintenance).'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
عزل التغذية وإقفالها، والانتظار حتى توقف المروحة، وكمامة عند تغيير الفلاتر.
المرجع: ASHRAE 62.1 / ASHRAE 180', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate and lock the supply, wait for the fan to stop, a mask when changing filters.
Reference: ASHRAE 62.1 / ASHRAE 180', 25, true, 1),
    ('D2', 'الفلاتر', 'Filters', 'تغيير أو تنظيف الفلاتر حسب فرق الضغط، والفلاتر الجديدة بالمقاس والكفاءة الصحيحة.
المرجع: ASHRAE 62.1 / ASHRAE 180', 'Filters changed or cleaned by pressure drop, new ones the right size and grade.
Reference: ASHRAE 62.1 / ASHRAE 180', 12, false, 2),
    ('D3', 'الملفات وصينية التصريف', 'Coils and drain pan', 'الملف نظيف، والصينية دون ماء راكد، والسيفون يعمل.
المرجع: ASHRAE 62.1 / ASHRAE 180', 'Coil clean, no standing water in the pan, trap working.
Reference: ASHRAE 62.1 / ASHRAE 180', 12, false, 3),
    ('D4', 'السيور والمحامل والمخمدات', 'Belts, bearings and dampers', 'السيور مشدودة، والمحامل مشحمة، والمخمدات تتحرك بحرية.
المرجع: ASHRAE 62.1 / ASHRAE 180', 'Belts tensioned, bearings greased, dampers move freely.
Reference: ASHRAE 62.1 / ASHRAE 180', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'وحدات مناولة الهواء'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — وحدات مناولة الهواء — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من ASHRAE 62.1 (جودة الهواء) وASHRAE 180 (صيانة أنظمة التكييف).', 'No SOP for this group; items follow ASHRAE 62.1 (air quality) and ASHRAE 180 (HVAC maintenance).'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• فرق ضغط الفلاتر ضمن حدود المصنّع
• حرارة هواء الإمداد حسب التصميم
• لا ماء راكد في الصينية
• لا اهتزاز أو صوت غير طبيعي
المرجع: ASHRAE 62.1 / ASHRAE 180', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Filter pressure drop within manufacturer limits
• Supply air temperature as designed
• No standing water in the pan
• No abnormal vibration or noise
Reference: ASHRAE 62.1 / ASHRAE 180', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'حرارة هواء الإمداد', 'Supply air temperature', 'قِس حرارة هواء الإمداد: ضمن التصميم.
المرجع: ASHRAE 62.1 / ASHRAE 180', 'Measure supply air: as designed.
Reference: ASHRAE 62.1 / ASHRAE 180', 10, false, 3),
    ('A4', 'التصريف يعمل', 'Drain works', 'لا ماء متجمع في الصينية بعد التشغيل.
المرجع: ASHRAE 62.1 / ASHRAE 180', 'No water collecting in the pan after running.
Reference: ASHRAE 62.1 / ASHRAE 180', 10, false, 4),
    ('A5', 'الأبواب والأغطية محكمة', 'Access doors sealed', 'أبواب الوحدة مغلقة بإحكام دون تسريب هواء.
المرجع: ASHRAE 62.1 / ASHRAE 180', 'Unit doors closed tight with no air leaks.
Reference: ASHRAE 62.1 / ASHRAE 180', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المولدات'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — المولدات — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من NFPA 110 (أنظمة الطاقة الاحتياطية) وISO 8528.', 'No SOP for this group; items follow NFPA 110 (emergency and standby power) and ISO 8528.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
وضع المولد على الإيقاف وفصل البطارية قبل العمل، وتهوية جيدة، ولا لهب قرب الوقود، وأوعية للزيت المستعمل.
المرجع: NFPA 110 / ISO 8528', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Generator set to off and battery disconnected before work, good ventilation, no flames near fuel, containers for used oil.
Reference: NFPA 110 / ISO 8528', 25, true, 1),
    ('D2', 'الزيت والفلاتر', 'Oil and filters', 'تغيير الزيت والفلاتر حسب الساعات، ومستوى الزيت صحيح.
المرجع: NFPA 110 / ISO 8528', 'Oil and filters changed by running hours, oil level correct.
Reference: NFPA 110 / ISO 8528', 12, false, 2),
    ('D3', 'التبريد والسيور', 'Cooling and belts', 'مستوى سائل التبريد، والسيور، والخراطيم دون تشقق.
المرجع: NFPA 110 / ISO 8528', 'Coolant level, belts and hoses with no cracks.
Reference: NFPA 110 / ISO 8528', 12, false, 3),
    ('D4', 'البطاريات والوقود', 'Batteries and fuel', 'جهد البطارية والشاحن، ومستوى الوقود، ولا تسريب.
المرجع: NFPA 110 / ISO 8528', 'Battery and charger voltage, fuel level, no leaks.
Reference: NFPA 110 / ISO 8528', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المولدات'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — المولدات — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من NFPA 110 (أنظمة الطاقة الاحتياطية) وISO 8528.', 'No SOP for this group; items follow NFPA 110 (emergency and standby power) and ISO 8528.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• الجهد والتردد ضمن ±5% من الاسمي تحت الحمل
• انتقال مفتاح التحويل الآلي (ATS) خلال 10 ثوانٍ
• حرارة وضغط الزيت ضمن حدود المصنّع
• لا تسريب وقود أو زيت أو ماء
المرجع: NFPA 110 / ISO 8528', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Voltage and frequency within ±5% of nominal under load
• Automatic transfer switch changes over within 10 s
• Temperature and oil pressure within manufacturer limits
• No fuel, oil or coolant leaks
Reference: NFPA 110 / ISO 8528', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'تشغيل تحت الحمل', 'Run under load', 'تشغيل 30 دقيقة على الأقل بحمل: الجهد والتردد مستقران.
المرجع: NFPA 110 / ISO 8528', 'Run at least 30 minutes on load: voltage and frequency steady.
Reference: NFPA 110 / ISO 8528', 10, false, 3),
    ('A4', 'اختبار التحويل الآلي', 'Automatic transfer test', 'افصل تغذية الشبكة: يبدأ المولد ويحمل خلال 10 ثوانٍ.
المرجع: NFPA 110 / ISO 8528', 'Cut the mains: the generator starts and takes load within 10 s.
Reference: NFPA 110 / ISO 8528', 10, false, 4),
    ('A5', 'الوضع على «آلي»', 'Left on AUTO', 'المولد متروك على وضع «آلي» لا «يدوي» أو «إيقاف».
المرجع: NFPA 110 / ISO 8528', 'The generator is left on AUTO, not manual or off.
Reference: NFPA 110 / ISO 8528', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المضخات'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — المضخات — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من معايير Hydraulic Institute، وNFPA 20 لمضخات الحريق.', 'No SOP for this group; items follow Hydraulic Institute practice, and NFPA 20 for fire pumps.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
عزل المحرك وإقفاله، وإغلاق محابس السحب والطرد وتفريغ الضغط قبل الفك. مضخات الحريق: إبلاغ غرفة التحكم ومراقبة بديلة.
المرجع: Hydraulic Institute / NFPA 20', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate and lock the motor, close suction and discharge valves and release pressure before opening. Fire pumps: tell the control room and keep a fire watch.
Reference: Hydraulic Institute / NFPA 20', 25, true, 1),
    ('D2', 'الحشوات والمانع الميكانيكي', 'Packing and mechanical seal', 'لا تسريب زائد من الحشوة أو المانع الميكانيكي.
المرجع: Hydraulic Institute / NFPA 20', 'No excessive leak from packing or mechanical seal.
Reference: Hydraulic Institute / NFPA 20', 12, false, 2),
    ('D3', 'المحامل والمحاذاة', 'Bearings and alignment', 'المحامل مشحمة، ومحاذاة المحرك والمضخة سليمة، ووصلة الكبلنج دون تآكل.
المرجع: Hydraulic Institute / NFPA 20', 'Bearings greased, motor and pump aligned, coupling not worn.
Reference: Hydraulic Institute / NFPA 20', 12, false, 3),
    ('D4', 'قراءات الضغط والتيار', 'Pressure and current readings', 'تسجيل ضغط السحب والطرد وتيار المحرك.
المرجع: Hydraulic Institute / NFPA 20', 'Suction and discharge pressure and motor current recorded.
Reference: Hydraulic Institute / NFPA 20', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'المضخات'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — المضخات — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من معايير Hydraulic Institute، وNFPA 20 لمضخات الحريق.', 'No SOP for this group; items follow Hydraulic Institute practice, and NFPA 20 for fire pumps.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• ضغط الطرد والتدفق حسب منحنى المضخة
• تيار المحرك ضمن لوحة البيانات
• لا اهتزاز أو حرارة غير طبيعية في المحامل
• لا تسريب
المرجع: Hydraulic Institute / NFPA 20', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Discharge pressure and flow on the pump curve
• Motor current within nameplate
• No abnormal vibration or bearing heat
• No leaks
Reference: Hydraulic Institute / NFPA 20', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'تشغيل وقراءة الضغط', 'Run and read pressure', 'شغّل المضخة: ضغط الطرد حسب التصميم، والتيار ضمن لوحة البيانات.
المرجع: Hydraulic Institute / NFPA 20', 'Run the pump: discharge pressure as designed, current within nameplate.
Reference: Hydraulic Institute / NFPA 20', 10, false, 3),
    ('A4', 'لا اهتزاز ولا تسريب', 'No vibration or leaks', 'اليد على جسم المحامل: لا حرارة أو اهتزاز زائد، ولا تسريب.
المرجع: Hydraulic Institute / NFPA 20', 'Hand on the bearing housing: no excess heat or vibration, no leaks.
Reference: Hydraulic Institute / NFPA 20', 10, false, 4),
    ('A5', 'المحابس والوضع الآلي', 'Valves and auto mode', 'محابس السحب والطرد مفتوحة، ولوحة المضخة على «آلي».
المرجع: Hydraulic Institute / NFPA 20', 'Suction and discharge valves open, pump panel on AUTO.
Reference: Hydraulic Institute / NFPA 20', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'خزانات المياه'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — خزانات المياه — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من إرشادات منظمة الصحة العالمية لمياه الشرب والمواصفات السعودية.', 'No SOP for this group; items follow WHO drinking-water guidelines and Saudi standards.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
تصريح دخول الأماكن المغلقة، وقياس الغازات والأكسجين قبل الدخول، ومراقب خارج الخزان، وتهوية مستمرة.
المرجع: WHO / SASO', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Confined-space entry permit, gas and oxygen tested before entry, a standby person outside, continuous ventilation.
Reference: WHO / SASO', 25, true, 1),
    ('D2', 'التفريغ والتنظيف', 'Emptied and cleaned', 'تفريغ الخزان وإزالة الرواسب وتنظيف الجدران بمواد معتمدة للمياه.
المرجع: WHO / SASO', 'Tank emptied, sediment removed, walls cleaned with products approved for drinking water.
Reference: WHO / SASO', 12, false, 2),
    ('D3', 'التعقيم', 'Disinfection', 'تعقيم بالكلور بالتركيز والمدة المعتمدين، ثم الشطف.
المرجع: WHO / SASO', 'Chlorinated at the approved strength and contact time, then flushed.
Reference: WHO / SASO', 12, false, 3),
    ('D4', 'الأغطية والفتحات', 'Covers and openings', 'الغطاء محكم ومقفل، وفتحات التهوية والفائض مغطاة بشبك ضد الحشرات.
المرجع: WHO / SASO', 'Lid tight and locked, vents and overflow screened against insects.
Reference: WHO / SASO', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'خزانات المياه'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — خزانات المياه — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من إرشادات منظمة الصحة العالمية لمياه الشرب والمواصفات السعودية.', 'No SOP for this group; items follow WHO drinking-water guidelines and Saudi standards.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• الكلور المتبقي 0.2–0.5 ملغم/لتر
• الماء صافٍ دون لون أو رائحة أو رواسب
• الأغطية محكمة ومقفلة والفتحات مغطاة
• لا تشققات أو تسريب في جسم الخزان
المرجع: WHO / SASO', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Residual chlorine 0.2–0.5 mg/L
• Water clear with no colour, smell or sediment
• Covers sealed and locked, openings screened
• No cracks or leaks in the tank
Reference: WHO / SASO', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'قياس الكلور المتبقي', 'Residual chlorine measured', 'قِس الكلور من صنبور قريب: 0.2–0.5 ملغم/لتر.
المرجع: WHO / SASO', 'Test chlorine at a nearby tap: 0.2–0.5 mg/L.
Reference: WHO / SASO', 10, false, 3),
    ('A4', 'صفاء الماء', 'Water clear', 'عينة في كوب شفاف: صافية دون رائحة.
المرجع: WHO / SASO', 'A sample in a clear glass: clear with no smell.
Reference: WHO / SASO', 10, false, 4),
    ('A5', 'الغطاء مقفل', 'Lid locked', 'غطاء الخزان مغلق ومقفل بعد الانتهاء.
المرجع: WHO / SASO', 'Tank lid closed and locked afterwards.
Reference: WHO / SASO', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الإنارة'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — الإنارة — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من كود الكهرباء السعودي SBC 401 والمعيار EN 12464 لمستويات الإضاءة.', 'No SOP for this group; items follow the Saudi electrical code SBC 401 and EN 12464 for light levels.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
فصل الدائرة من اللوحة وإقفالها واختبار انعدام الجهد، وسلم أو رافعة آمنة.
المرجع: SBC 401 / EN 12464', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
Isolate the circuit at the board, lock it and prove it dead, a safe ladder or lift.
Reference: SBC 401 / EN 12464', 25, true, 1),
    ('D2', 'استبدال التالف بالمطابق', 'Faulty fittings replaced like for like', 'المصباح أو الكشاف الجديد بنفس القدرة واللون ودرجة الحماية (IP).
المرجع: SBC 401 / EN 12464', 'The new lamp or fitting has the same wattage, colour and IP rating.
Reference: SBC 401 / EN 12464', 12, false, 2),
    ('D3', 'الوصلات والتثبيت', 'Connections and fixing', 'الوصلات داخل علبة مغلقة، والكشاف مثبت جيداً.
المرجع: SBC 401 / EN 12464', 'Connections inside a closed box, fitting fixed firmly.
Reference: SBC 401 / EN 12464', 12, false, 3),
    ('D4', 'إنارة الطوارئ', 'Emergency lighting', 'إنارة الطوارئ ولوحات المخارج تعمل على البطارية.
المرجع: SBC 401 / EN 12464', 'Emergency lights and exit signs work on battery.
Reference: SBC 401 / EN 12464', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'الإنارة'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — الإنارة — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من كود الكهرباء السعودي SBC 401 والمعيار EN 12464 لمستويات الإضاءة.', 'No SOP for this group; items follow the Saudi electrical code SBC 401 and EN 12464 for light levels.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• كل الإنارة في المنطقة تعمل
• إنارة الطوارئ تعمل على البطارية 90 دقيقة على الأقل
• مستوى الإضاءة حسب الاستخدام (مثلاً 100–200 لوكس للممرات)
• درجة الحماية (IP) مناسبة للمواقع الخارجية
المرجع: SBC 401 / EN 12464', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• All lighting in the area works
• Emergency lighting runs on battery for at least 90 minutes
• Light level fits the use (e.g. 100–200 lux for walkways)
• IP rating suits outdoor locations
Reference: SBC 401 / EN 12464', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'الإنارة تعمل', 'Lights work', 'شغّل الدائرة: كل الكشافات تعمل دون رمش.
المرجع: SBC 401 / EN 12464', 'Switch the circuit on: every fitting works with no flicker.
Reference: SBC 401 / EN 12464', 10, false, 3),
    ('A4', 'اختبار إنارة الطوارئ', 'Emergency lighting test', 'افصل التغذية: تعمل إنارة الطوارئ ولوحات المخارج.
المرجع: SBC 401 / EN 12464', 'Cut the supply: emergency lights and exit signs come on.
Reference: SBC 401 / EN 12464', 10, false, 4),
    ('A5', 'الأغطية محكمة', 'Covers tight', 'أغطية الكشافات الخارجية محكمة ضد الغبار والماء.
المرجع: SBC 401 / EN 12464', 'Outdoor fitting covers sealed against dust and water.
Reference: SBC 401 / EN 12464', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'كاميرات المراقبة'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'during', 1, 'فحص أثناء التنفيذ — كاميرات المراقبة — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من المعيار IEC 62676 لأنظمة المراقبة بالفيديو.', 'No SOP for this group; items follow IEC 62676 for video surveillance systems.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'during' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('D1', 'الصحة والسلامة وتصاريح العمل', 'Health, safety and work permits', 'اطلب تصريح العمل وتقييم المخاطر. تأكد من العزل والإقفال (LOTO) بقفل وبطاقة باسم الفني، وأن الفني اختبر انعدام الجهد أو الضغط قبل اللمس، وأن معدات الوقاية مناسبة للعمل. أي نقص هنا يُسقط الفحص.
سلم أو رافعة آمنة، وإبلاغ غرفة التحكم قبل فصل أي كاميرا.
المرجع: IEC 62676', 'Ask for the permit to work and the risk assessment. Check lockout/tagout with a lock and tag in the technician''s name, that the technician proved the equipment dead or depressurised before touching it, and that PPE suits the job. Any gap here fails the inspection.
A safe ladder or lift, and tell the control room before taking any camera off-line.
Reference: IEC 62676', 25, true, 1),
    ('D2', 'تنظيف العدسة والغلاف', 'Lens and housing cleaned', 'العدسة والغلاف نظيفان دون غبار أو رطوبة داخلية.
المرجع: IEC 62676', 'Lens and housing clean with no dust or moisture inside.
Reference: IEC 62676', 12, false, 2),
    ('D3', 'الزاوية والتثبيت', 'Angle and fixing', 'الكاميرا مثبتة وتغطي المنطقة المحددة لها.
المرجع: IEC 62676', 'The camera is fixed and covers its assigned area.
Reference: IEC 62676', 12, false, 3),
    ('D4', 'الوصلات والتغذية', 'Connections and power', 'الكابلات محمية، والوصلات خارجية مقاومة للماء.
المرجع: IEC 62676', 'Cables protected, outdoor joints waterproof.
Reference: IEC 62676', 11, false, 4),
    ('D5', 'المواد وقطع الغيار المعتمدة', 'Approved materials and spare parts', 'اطلب رؤية القطعة أو علبتها: رقمها مطابق للمواصفة أو لتوصية المصنّع، وجديدة، ومسجلة في أمر العمل.', 'Ask to see the part or its box: its number matches the specification or manufacturer guidance, it is new, and it is recorded on the work order.', 10, false, 5),
    ('D6', 'كفاءة الفني وأجهزة القياس المعايرة', 'Technician competence and calibrated instruments', 'اسأل عن تأهيل الفني لهذا العمل. افحص ملصق المعايرة على أجهزة القياس (التاريخ ساري) والعدد المعزولة عند العمل الكهربائي.', 'Ask about the technician''s qualification for this job. Check the calibration label on measuring instruments (in date) and insulated tools for electrical work.', 10, false, 6),
    ('D7', 'حماية الموقع والأصول المجاورة والبيئة', 'Protection of the site, nearby assets and environment', 'حواجز ولوحات تحذير حول منطقة العمل، وحماية الأرضيات والأصول المجاورة، وأوعية للمخلفات والتسربات. في المخيمات: ممر آمن للحجاج بعيداً عن العمل.', 'Barriers and warning signs around the work area, floors and nearby assets protected, containers for waste and spills. In camps: a safe path for pilgrims away from the work.', 10, false, 7),
    ('D8', 'الحضور وزمن الاستجابة', 'Attendance and response time', 'قارن وقت الوصول المسجل بالموعد المجدول، أو بزمن الاستجابة لأولوية أمر العمل (عادي/عالي/طارئ).', 'Compare the recorded arrival time with the schedule, or with the response time for the work order priority (normal/high/emergency).', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

WITH g AS (SELECT id FROM asset_groups WHERE name = 'كاميرات المراقبة'),
n AS (SELECT nextval(pg_get_serial_sequence('checklist_templates', 'id')) AS id),
t AS (
    INSERT INTO checklist_templates (id, stage, version, name, active, asset_group_id, family_id, sop, sop_en)
    OVERRIDING SYSTEM VALUE
    SELECT n.id, 'after', 1, 'فحص بعد التنفيذ — كاميرات المراقبة — الإصدار 1', true, g.id, n.id, 'لا يوجد إجراء تشغيل موحد لهذه المجموعة؛ البنود من المعيار IEC 62676 لأنظمة المراقبة بالفيديو.', 'No SOP for this group; items follow IEC 62676 for video surveillance systems.'
    FROM g, n
    WHERE NOT EXISTS (SELECT 1 FROM checklist_templates x WHERE x.asset_group_id = g.id AND x.stage = 'after' AND x.active)
    RETURNING id
)
INSERT INTO template_criteria (template_id, code, label, label_en, guidance, guidance_en, weight, is_critical, sort)
SELECT t.id, v.code, v.label, v.label_en, v.g, v.ge, v.w, v.crit, v.sort
FROM t, (VALUES
    ('A1', 'الاختبار التشغيلي بعد الصيانة', 'Functional test after maintenance', 'شغّل الأصل أمامك. يعمل دون إنذار أو صوت أو حرارة غير طبيعية، والقراءات ضمن القيم التصميمية، والعطل الأصلي لم يتكرر.
القيم المقبولة:
• صورة واضحة نهاراً وليلاً
• التسجيل يعمل ومدة الاحتفاظ حسب السياسة
• الوقت والتاريخ صحيحان على الصورة
• لا فقد للإشارة في غرفة التحكم
المرجع: IEC 62676', 'Run the asset in front of you. It works without alarms or abnormal noise or heat, readings are within design values, and the original fault has not come back.
Acceptance values:
• Clear picture by day and night
• Recording works and retention meets policy
• Time and date correct on the image
• No signal loss in the control room
Reference: IEC 62676', 25, true, 1),
    ('A2', 'الإعادة الآمنة للخدمة', 'Safe return to service', 'الأقفال والبطاقات أزيلت بعد إخلاء الموقع، والأغطية والحمايات وملصقات التعريف والتحذير في مكانها، وسُلّم الأصل للمشغّل.', 'Locks and tags removed after the area was cleared, covers, guards and identification and warning labels back in place, and the asset handed back to the operator.', 15, true, 2),
    ('A3', 'الصورة في غرفة التحكم', 'Picture in the control room', 'اتصل بغرفة التحكم: الصورة واضحة والزاوية صحيحة.
المرجع: IEC 62676', 'Call the control room: the picture is clear and the angle right.
Reference: IEC 62676', 10, false, 3),
    ('A4', 'التسجيل', 'Recording', 'استرجاع مقطع من آخر ساعة: يعمل.
المرجع: IEC 62676', 'Play back a clip from the last hour: it works.
Reference: IEC 62676', 10, false, 4),
    ('A5', 'الوقت والتاريخ', 'Time and date', 'الوقت على الصورة يطابق الوقت الفعلي.
المرجع: IEC 62676', 'The time on the image matches the real time.
Reference: IEC 62676', 10, false, 5),
    ('A6', 'جودة التنفيذ والتشطيب', 'Workmanship and finish', 'التوصيلات محكمة ومثبتة، والتثبيت سليم، ولا أسلاك أو مواسير مكشوفة، والتشطيب مطابق لما كان عليه.', 'Connections tight and secured, fixings sound, no exposed wiring or pipes, finish as it was.', 10, false, 6),
    ('A7', 'نظافة الموقع بعد العمل', 'Site cleanliness after work', 'لا مخلفات أو عدد أو قطع قديمة في الموقع، والأرضية نظيفة، والموقع عاد لحالته الطبيعية.', 'No waste, tools or old parts left on site, the floor is clean and the site is back to normal.', 10, false, 7),
    ('A8', 'التوثيق وإغلاق أمر العمل', 'Documentation and work order closure', 'في ماكسيمو: أمر عمل منشأ لهذا العمل، والقراءات الفنية مسجلة في حقول أمر العمل قبل الإغلاق، وصور الحالة مرفقة، وتقييم الاستشاري المشرف قبل معالجة أمر العمل.', 'In Maximo: a work order exists for this job, technical readings are in the work order fields before closing, condition photos are attached, and the supervising consultant has assessed it before the work order is processed.', 10, false, 8)
) AS v(code, label, label_en, g, ge, w, crit, sort);

-- +goose Down
DELETE FROM checklist_templates t
WHERE t.sop <> '' AND t.asset_group_id IS NOT NULL AND t.version = 1 AND t.created_by IS NULL
  AND NOT EXISTS (SELECT 1 FROM inspections i WHERE i.template_id = t.id);
ALTER TABLE checklist_templates DROP COLUMN sop, DROP COLUMN sop_en;
ALTER TABLE template_criteria DROP COLUMN guidance, DROP COLUMN guidance_en;
