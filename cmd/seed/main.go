// Command seed fills a development database with realistic dummy data:
// inspectors, contractors and work orders spread over the last months, with
// submitted during/after inspections, findings and the statuses they imply.
// Scores come from domain.Evaluate and statuses from domain.NextWOStatus, so
// the data obeys the same rules as data entered through the app.
//
//	go run ./cmd/seed            # refuses if work orders already exist
//	go run ./cmd/seed -reset     # wipes work orders, contractors and demo users first
//
// It never runs when APP_ENV=production.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"math"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HZamzami/kidana-quality/internal/auth"
	"github.com/HZamzami/kidana-quality/internal/config"
	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/storage"
	"github.com/HZamzami/kidana-quality/internal/web"
)

const (
	demoDomain   = "demo.kidana.local"
	demoPassword = "demo-password"
)

func main() {
	n := flag.Int("n", 150, "number of work orders")
	reset := flag.Bool("reset", false, "delete existing work orders, contractors and demo users first")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(log, *n, *reset); err != nil {
		log.Error("seed failed", slog.Any("err", err))
		os.Exit(1)
	}
}

func run(log *slog.Logger, n int, reset bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if !cfg.IsDev() {
		return errors.New("refusing to seed dummy data when APP_ENV=production")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}

	var existing int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM work_orders").Scan(&existing); err != nil {
		return err
	}
	if existing > 0 && !reset {
		return fmt.Errorf("the database already has %d work orders; run with -reset to replace them", existing)
	}

	hash, err := auth.HashPassword(demoPassword)
	if err != nil {
		return err
	}
	store, err := storage.NewDisk(cfg.UploadDir, cfg.MaxUploadBytes)
	if err != nil {
		return err
	}
	s := &seeder{rng: rand.New(rand.NewPCG(2026, 11)), today: today(), hash: hash, store: store, key: cfg.SigningKey} //nolint:gosec // dummy data, not security
	err = db.InTx(ctx, pool, func(tx pgx.Tx) error {
		if reset {
			// Targeted deletes, not TRUNCATE ... CASCADE: users reference
			// contractors, and a cascade would also empty users and checklists.
			for _, q := range []string{
				`DELETE FROM drills`, // فرضيات (their results and photos go with them)
				`DELETE FROM drill_plans`,
				`DELETE FROM incidents`,   // also those without a work order
				`DELETE FROM work_orders`, // inspections, findings, photos and assignments go with them
				`DELETE FROM audit_log`,
				`DELETE FROM users WHERE email LIKE '%@` + demoDomain + `'`,
				`DELETE FROM contractors WHERE id NOT IN (SELECT contractor_id FROM users WHERE contractor_id IS NOT NULL)`, // old portal accounts keep theirs
				`DELETE FROM assets`,
			} {
				if _, err := tx.Exec(ctx, q); err != nil {
					return err
				}
			}
		}
		s.tx, s.q = tx, gen.New(tx)
		if err := ensureAdmin(ctx, tx, cfg); err != nil {
			return err
		}
		admins, err := s.q.ListAdmins(ctx)
		if err != nil || len(admins) == 0 {
			return errors.Join(err, errors.New("no admin to sign quality approvals"))
		}
		s.admin = lookup{admins[0].ID, admins[0].Name}
		return s.seed(ctx, n)
	})
	if err != nil {
		for _, k := range s.signFiles {
			_ = store.Delete(ctx, k)
		}
		return err
	}
	log.Info("seeded dummy data",
		slog.Int("work_orders", n), slog.Int("inspections", s.inspections), slog.Int("findings", s.findings), slog.Int("incidents", s.incidents), slog.Int("records", s.records),
		slog.Int("signatures", s.signatures),
		slog.String("inspector_login", "insp1@"+demoDomain), slog.String("drill_evaluator_login", "frd1@"+demoDomain),
		slog.String("password", demoPassword))
	return nil
}

// ensureAdmin creates the ADMIN_* account when no admin exists. The server
// only does this for an empty users table, which the demo inspectors would
// otherwise prevent when seeding runs before the first start.
func ensureAdmin(ctx context.Context, tx pgx.Tx, cfg config.Config) error {
	var admins int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM users WHERE role = 'admin'").Scan(&admins); err != nil || admins > 0 {
		return err
	}
	if cfg.AdminEmail == "" || cfg.AdminPassword == "" {
		return errors.New("no admin exists: set ADMIN_EMAIL and ADMIN_PASSWORD in .env")
	}
	hash, err := auth.HashPassword(cfg.AdminPassword)
	if err != nil {
		return err
	}
	_, err = gen.New(tx).CreateUser(ctx, gen.CreateUserParams{
		Email: cfg.AdminEmail, Name: cfg.AdminName, Role: gen.UserRoleAdmin, PasswordHash: hash,
	})
	return err
}

// today is midnight UTC of the current Riyadh date, like DATE values from Postgres.
func today() time.Time {
	y, m, d := time.Now().In(dates.Riyadh).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

type lookup struct {
	ID   int64
	Name string
}

type checklist struct {
	TemplateID int64
	Criteria   []gen.TemplateCriterion
}

// listFor is the checklist the app would pick for a work order: its asset
// group's own list (from the SOPs), else its system's, else the general one.
func (s *seeder) listFor(ctx context.Context, woID int64, stage gen.InspectionStage) (checklist, error) {
	var sys, group int64
	if err := s.tx.QueryRow(ctx, `SELECT system_id, asset_group_id FROM work_orders WHERE id = $1`, woID).Scan(&sys, &group); err != nil {
		return checklist{}, err
	}
	t, err := s.q.PickActiveTemplate(ctx, gen.PickActiveTemplateParams{Stage: stage, SystemID: sys, AssetGroupID: group})
	if err != nil {
		return checklist{}, err
	}
	if c, ok := s.byTemplate[t.ID]; ok {
		return c, nil
	}
	cs, err := s.q.ListCriteria(ctx, t.ID)
	if err != nil {
		return checklist{}, err
	}
	c := checklist{TemplateID: t.ID, Criteria: cs}
	s.byTemplate[t.ID] = c
	return c, nil
}

type contractor struct {
	ID      int64
	Name    string
	Quality float64 // chance a criterion is fully compliant
}

type seeder struct {
	tx    pgx.Tx // for backdating timestamps the queries set to now()
	q     *gen.Queries
	rng   *rand.Rand
	today time.Time
	hash  string

	sites, systems, groups []lookup
	contractors            []contractor
	inspectors             []int64
	byTemplate             map[int64]checklist

	store     storage.Store
	key       []byte           // signing key, so demo signatures verify
	admin     lookup           // signs quality approvals
	names     map[int64]string // inspector names
	sitePins  map[int64]domain.Pin
	woPins    map[int64]domain.Pin // where each job is (for inspection GPS fixes)
	signFiles []string             // stored images, removed if seeding fails

	inspections, findings, signatures, incidents, records int
}

func (s *seeder) seed(ctx context.Context, n int) error {
	if err := s.loadReference(ctx); err != nil {
		return err
	}
	if err := s.createPeople(ctx); err != nil {
		return err
	}
	// Oldest first, so the newest work orders are listed first in the app.
	start := s.today.AddDate(0, 0, -180)
	seq := map[gen.WoType]int{}
	for i := range n {
		planned := start.AddDate(0, 0, i*185/n+s.rng.IntN(5))
		if err := s.workOrder(ctx, planned, seq); err != nil {
			return err
		}
	}
	return s.drills(ctx)
}

func (s *seeder) loadReference(ctx context.Context) error {
	sites, err := s.q.ListActiveSites(ctx)
	if err != nil {
		return err
	}
	s.sitePins, s.woPins = map[int64]domain.Pin{}, map[int64]domain.Pin{}
	for _, x := range sites {
		s.sites = append(s.sites, lookup{x.ID, x.Name})
		c, ok := siteCentres[x.Name] // where the demo GPS fixes are drawn
		if !ok {
			c = siteCentres["حمى المشاعر"]
		}
		s.sitePins[x.ID] = c
	}
	systems, err := s.q.ListActiveSystems(ctx)
	if err != nil {
		return err
	}
	for _, x := range systems {
		s.systems = append(s.systems, lookup{x.ID, x.Name})
	}
	groups, err := s.q.ListActiveAssetGroups(ctx)
	if err != nil {
		return err
	}
	for _, x := range groups {
		s.groups = append(s.groups, lookup{x.ID, x.Name})
	}
	if len(s.sites) == 0 || len(s.systems) == 0 || len(s.groups) == 0 {
		return errors.New("sites, systems and asset groups must exist (see migration 00002)")
	}
	s.byTemplate = map[int64]checklist{}
	return nil
}

// siteCentres are approximate centres of the sites, only for drawing demo
// GPS fixes (sites carry no pins).
var siteCentres = map[string]domain.Pin{
	"منى":         {Lat: 21.4133, Lng: 39.8933},
	"عرفات":       {Lat: 21.3549, Lng: 39.9842},
	"مزدلفة":      {Lat: 21.3836, Lng: 39.9367},
	"حمى المشاعر": {Lat: 21.3990, Lng: 39.9100},
}

func (s *seeder) createPeople(ctx context.Context) error {
	s.names = map[int64]string{}
	for i, name := range []string{"عبدالله الحربي", "فهد الغامدي", "سعد القحطاني", "ماجد الزهراني"} {
		u, err := s.q.CreateUser(ctx, gen.CreateUserParams{
			Email: fmt.Sprintf("insp%d@%s", i+1, demoDomain), Name: name, Role: gen.UserRoleInspector, PasswordHash: s.hash,
		})
		if err != nil {
			return err
		}
		s.inspectors = append(s.inspectors, u.ID)
		s.names[u.ID] = name
		if i == 0 { // the first inspector has a saved signature to try one-tap signing
			key, _, _, err := s.store.Save(ctx, bytes.NewReader(signatureImage(s.rng, 7)))
			if err != nil {
				return err
			}
			s.signFiles = append(s.signFiles, key)
			if err := s.q.SetUserSignature(ctx, gen.SetUserSignatureParams{SignatureKey: &key, ID: u.ID}); err != nil {
				return err
			}
		}
	}
	for _, c := range []struct {
		name, nameEn, contact, phone string
		quality                      float64
	}{
		{"شركة الأنظمة المتكاملة للصيانة", "Integrated Systems Maintenance Co.", "خالد العتيبي", "0551234567", 0.90},
		{"مؤسسة الريان للمقاولات", "Al-Rayyan Contracting Est.", "أحمد الشهري", "0559876543", 0.82},
		{"شركة البيئة الحديثة", "Modern Environment Co.", "ناصر المالكي", "0504567890", 0.76},
		{"مجموعة الإتقان الفنية", "Al-Itqan Technical Group", "تركي الدوسري", "0532345678", 0.86},
		{"شركة الصيانة الشاملة", "Comprehensive Maintenance Co.", "يوسف البقمي", "0546543210", 0.70},
		{"مؤسسة أركان التشغيل", "Arkan Operations Est.", "سلطان العمري", "0567890123", 0.80},
	} {
		x, err := s.q.CreateContractor(ctx, gen.CreateContractorParams{Name: c.name, NameEn: c.nameEn, ContactName: c.contact, Phone: c.phone})
		if err != nil {
			return err
		}
		s.contractors = append(s.contractors, contractor{x.ID, c.name, c.quality})
	}
	return nil
}

// groupsBySystem pairs systems with plausible asset groups: a system whose
// name contains the key draws from those groups (matched by name prefix, so
// edited lists still work); any other system draws from every group.
var groupsBySystem = map[string][]string{
	"المصاعد":       {"المصاعد"},
	"الحريق":        {"شبكات الرشاشات", "لوحات إنذار الحريق", "المضخات"},
	"مياه الشرب":    {"المضخات", "خزانات المياه"},
	"دورات المياه":  {"المضخات", "خزانات المياه", "الإنارة", "الأبواب والنوافذ"},
	"الجهد الحراري": {"المضخات", "وحدات مناولة الهواء", "وحدات التكييف المنفصلة"},
	"تظليل":         {"الإنارة", "المضخات"},
	"مخيمات":        {"وحدات التكييف المنفصلة", "الإنارة", "لوحات التوزيع", "شبكات الرشاشات"},
	"أبراج":         {"المبردات", "وحدات مناولة الهواء", "المصاعد", "لوحات التوزيع", "الإنارة"},
	"مباني":         {"المبردات", "وحدات مناولة الهواء", "وحدات التكييف المنفصلة", "لوحات التوزيع"},
	"امن":           {"كاميرات المراقبة", "لوحات إنذار الحريق"},
	"قطار":          {"لوحات التوزيع", "المولدات", "كاميرات المراقبة"},
	"الجمرات":       {"المصاعد", "الإنارة", "وحدات مناولة الهواء", "كاميرات المراقبة"},
	"محطة":          {"المضخات", "المولدات", "لوحات التوزيع"},
}

var assetPrefix = map[string]string{
	"المبردات": "CH", "وحدات مناولة": "AHU", "وحدات التكييف": "SPL", "لوحات التوزيع": "DB", "المولدات": "GEN",
	"المضخات": "PMP", "خزانات": "TNK", "شبكات": "SPR", "لوحات إنذار": "FAP", "المصاعد": "LFT", "الإنارة": "LGT",
	"كاميرات": "CAM", "الأبواب": "DR",
}

var pmTasks = []string{
	"صيانة وقائية دورية وفق الخطة الشهرية",
	"فحص وتنظيف وقياس القراءات التشغيلية",
	"صيانة ربع سنوية واستبدال المرشحات",
	"اختبار تشغيلي وشد التوصيلات",
}

var woTasks = []string{
	"بلاغ: الوحدة لا تعمل بالكفاءة المطلوبة",
	"بلاغ: صوت غير طبيعي أثناء التشغيل",
	"بلاغ: تسرب ظاهر حول المعدة",
	"بلاغ: انقطاع متكرر وفصل القاطع",
	"بلاغ: عطل في لوحة التحكم وإنذار مستمر",
}

var technicians = []string{"محمد علي", "رامي حسن", "عمر خان", "سامر يوسف", "جمال أحمد", "وليد محمود", "أنور شريف", "حسين عباس"}

func (s *seeder) pick(xs []lookup) lookup { return xs[s.rng.IntN(len(xs))] }

func (s *seeder) groupFor(system string) lookup {
	for key, names := range groupsBySystem {
		if !strings.Contains(system, key) {
			continue
		}
		var match []lookup
		for _, g := range s.groups {
			for _, n := range names {
				if strings.HasPrefix(g.Name, n) {
					match = append(match, g)
				}
			}
		}
		if len(match) > 0 {
			return s.pick(match)
		}
	}
	return s.pick(s.groups)
}

func (s *seeder) assetCode(group, site string) string {
	code := "AST"
	for prefix, c := range assetPrefix {
		if strings.HasPrefix(group, prefix) {
			code = c
		}
	}
	siteCode := map[string]string{"منى": "MN", "عرفات": "AR", "مزدلفة": "MZ", "حمى المشاعر": "EX"}[site]
	if siteCode == "" {
		siteCode = "HQ"
	}
	return fmt.Sprintf("%s-%s-%03d", code, siteCode, 1+s.rng.IntN(240))
}

func (s *seeder) chance(p float64) bool { return s.rng.Float64() < p }

func (s *seeder) workOrder(ctx context.Context, planned time.Time, seq map[gen.WoType]int) error {
	typ := gen.WoTypePM
	switch r := s.rng.Float64(); {
	case r < 0.35:
		typ = gen.WoTypeCM
	case r < 0.43:
		typ = gen.WoTypeEM
	case r < 0.50:
		typ = gen.WoTypePdM
	}
	seq[typ]++
	priority := gen.WoPriorityNormal
	if typ == gen.WoTypeEM {
		priority = gen.WoPriorityEmergency
	} else if typ == gen.WoTypeCM {
		switch r := s.rng.Float64(); {
		case r < 0.15:
			priority = gen.WoPriorityEmergency
		case r < 0.45:
			priority = gen.WoPriorityHigh
		}
	} else if s.chance(0.1) {
		priority = gen.WoPriorityHigh
	}
	site := s.pick(s.sites)
	system := s.pick(s.systems)
	group := s.groupFor(system.Name)
	c := s.contractors[s.rng.IntN(len(s.contractors))]
	task := pmTasks[s.rng.IntN(len(pmTasks))]
	if typ == gen.WoTypeCM || typ == gen.WoTypeEM {
		task = woTasks[s.rng.IntN(len(woTasks))]
	}

	// Work planned in the last week may not be done yet.
	var actual *time.Time
	if planned.Before(s.today.AddDate(0, 0, -7)) || s.chance(0.4) {
		delay := []int{-1, 0, 0, 0, 0, 1, 1, 2, 3, 5, 8}[s.rng.IntN(11)]
		a := planned.AddDate(0, 0, delay)
		if a.After(s.today) {
			a = s.today
		}
		actual = &a
	}
	if planned.After(s.today) {
		actual = nil
	}

	// The job sits within ~400 m of its site's centre; inspection GPS fixes
	// are drawn around it.
	centre := s.sitePins[site.ID]
	pin := domain.Pin{
		Lat: math.Round((centre.Lat+(s.rng.Float64()-0.5)*0.008)*1e6) / 1e6,
		Lng: math.Round((centre.Lng+(s.rng.Float64()-0.5)*0.008)*1e6) / 1e6,
	}
	maximo := ""
	if s.chance(0.6) {
		maximo = fmt.Sprintf("%d", 7400000+s.rng.IntN(99999))
	}
	wo, err := s.q.CreateWorkOrder(ctx, gen.CreateWorkOrderParams{
		Ref: fmt.Sprintf("%s-%d-%04d", typ, planned.Year(), 1000+seq[typ]), Type: typ,
		SiteID: site.ID, Location: fmt.Sprintf("مخيم %d — الوحدة %d", 100+s.rng.IntN(400), 1+s.rng.IntN(8)),
		SystemID: system.ID, AssetGroupID: group.ID, Asset: s.assetCode(group.Name, site.Name),
		ContractorID: &c.ID, Technician: technicians[s.rng.IntN(len(technicians))], Priority: priority,
		Description: task, PlannedDate: &planned, ActualDate: actual, MaximoRef: maximo,
	})
	if err != nil {
		return err
	}
	assetID, err := s.q.EnsureAsset(ctx, gen.EnsureAssetParams{
		Code: wo.Asset, SiteID: &wo.SiteID, SystemID: &wo.SystemID, AssetGroupID: &wo.AssetGroupID, Location: wo.Location,
	})
	if err != nil {
		return err
	}
	if err := s.q.SetWorkOrderAsset(ctx, gen.SetWorkOrderAssetParams{ID: wo.ID, AssetID: &assetID}); err != nil {
		return err
	}
	s.woPins[wo.ID] = pin
	// Registered a few days before it was due, as it would be in the CMMS.
	registered := planned.AddDate(0, 0, -1-s.rng.IntN(6)).Add(8*time.Hour + time.Duration(s.rng.IntN(9*60))*time.Minute)
	if _, err := s.tx.Exec(ctx, "UPDATE work_orders SET created_at = $2::timestamptz, updated_at = $2::timestamptz, reported_on = ($2::timestamptz)::date WHERE id = $1", wo.ID, registered); err != nil {
		return err
	}

	if actual == nil {
		// Not done yet: sometimes inspected while the work is under way.
		if !planned.After(s.today) && s.chance(0.35) {
			if _, err := s.inspect(ctx, wo.ID, gen.InspectionStageDuring, 1, planned, c); err != nil {
				return err
			}
		}
		if err := s.assign(ctx, wo.ID, gen.InspectionStageAfter, planned.AddDate(0, 0, 3), gen.AssignmentReasonManual); err != nil {
			return err
		}
		return s.finish(ctx, wo.ID, false)
	}
	if s.chance(0.03) {
		return s.q.SetWorkOrderStatus(ctx, gen.SetWorkOrderStatusParams{ID: wo.ID, Status: gen.WoStatusCancelled})
	}
	if s.chance(0.55) {
		day := planned
		if actual.After(planned) {
			day = planned.AddDate(0, 0, s.rng.IntN(int(actual.Sub(planned).Hours()/24)+1))
		}
		if _, err := s.inspect(ctx, wo.ID, gen.InspectionStageDuring, 1, day, c); err != nil {
			return err
		}
	}
	if s.chance(0.1) {
		// done, after-work inspection still pending
		if err := s.assign(ctx, wo.ID, gen.InspectionStageAfter, actual.AddDate(0, 0, 2), gen.AssignmentReasonManual); err != nil {
			return err
		}
		return s.finish(ctx, wo.ID, true)
	}
	day := minDate(actual.AddDate(0, 0, s.rng.IntN(3)), s.today)
	passed := false
	for attempt := 1; attempt <= 3; attempt++ {
		var err error
		if passed, err = s.inspect(ctx, wo.ID, gen.InspectionStageAfter, attempt, day, c); err != nil {
			return err
		}
		next := day.AddDate(0, 0, 3+s.rng.IntN(5))
		if passed || next.After(s.today) || s.chance(0.2) {
			break // passed, too recent to re-inspect, or the contractor has not fixed it yet
		}
		day = next
		c.Quality = min(c.Quality+0.08, 0.97) // the re-inspection follows a fix
	}
	if !passed {
		if err := s.assign(ctx, wo.ID, gen.InspectionStageAfter, day.AddDate(0, 0, 7), gen.AssignmentReasonReinspection); err != nil {
			return err
		}
	}
	return s.finish(ctx, wo.ID, true)
}

func minDate(a, b time.Time) time.Time {
	if a.After(b) {
		return b
	}
	return a
}

// rate picks a rating; quality is the chance of full compliance.
func (s *seeder) rate(c gen.TemplateCriterion, quality float64) domain.Rating {
	if c.IsCritical {
		quality = min(quality+0.12, 0.99) // safety items are watched closely and rarely fail outright
	}
	r := s.rng.Float64()
	switch {
	case !c.IsCritical && r < 0.04:
		return domain.RatingNA
	case r < quality:
		return domain.RatingCompliant
	case r < quality+(1-quality)*0.6:
		return domain.RatingPartial
	}
	return domain.RatingNonCompliant
}

// findingText is keyed by criterion label: the per-asset lists reuse the
// general labels under other codes.
var findingText = map[string][2]string{
	"الصحة والسلامة وتصاريح العمل":           {"لا يوجد عزل وإقفال (LOTO) على مصدر الطاقة أثناء العمل", "إيقاف العمل فوراً وتطبيق العزل والإقفال قبل الاستئناف"},
	"الالتزام بالإجراء المعتمد وقائمة الفحص": {"تخطي خطوات من قائمة الفحص المعتمدة للأصل", "إعادة تنفيذ الخطوات الناقصة وفق الإجراء المعتمد"},
	"المواد وقطع الغيار المعتمدة":            {"استخدام قطعة غيار غير مطابقة للمواصفات", "استبدال القطعة بأخرى معتمدة وتقديم شهادة المطابقة"},
	"كفاءة الفني وأجهزة القياس المعايرة":     {"جهاز القياس منتهي المعايرة", "استخدام جهاز معاير وإعادة أخذ القراءات"},
	"حماية الموقع والأصول المجاورة والبيئة":  {"منطقة العمل غير معزولة بالحواجز واللوحات التحذيرية", "عزل منطقة العمل وتركيب اللوحات التحذيرية"},
	"الحضور وزمن الاستجابة":                  {"تأخر وصول الفريق عن الموعد المجدول", "الالتزام بالجدول وتقديم خطة لتحسين زمن الاستجابة"},
	"الاختبار التشغيلي بعد الصيانة":          {"الأصل لا يعمل ضمن القيم التصميمية بعد الصيانة", "معالجة العطل وإعادة الاختبار التشغيلي بحضور المدقق"},
	"الإعادة الآمنة للخدمة":                  {"لم تُعد الأغطية والحمايات إلى مكانها بعد العمل", "إعادة تركيب الحمايات والملصقات قبل تسليم الأصل"},
	"اكتمال قائمة الفحص والقراءات":           {"قراءات تشغيلية ناقصة في قائمة الفحص", "استكمال القراءات وإرفاقها في أمر العمل"},
	"جودة التنفيذ والتشطيب":                  {"توصيلات غير مثبتة بإحكام وتشطيب غير مكتمل", "إحكام التوصيلات واستكمال التشطيب"},
	"نظافة الموقع بعد العمل":                 {"مخلفات متروكة في موقع العمل", "إزالة المخلفات وتنظيف الموقع"},
	"التوثيق وإغلاق أمر العمل":               {"لم تُرفق صور قبل وبعد ولم يُغلق أمر العمل في النظام", "إرفاق الصور وإغلاق أمر العمل في نظام إدارة الصيانة"},
}

// inspect creates and submits one inspection, raising findings when it fails.
func (s *seeder) inspect(ctx context.Context, woID int64, stage gen.InspectionStage, attempt int, day time.Time, c contractor) (bool, error) {
	list, err := s.listFor(ctx, woID, stage)
	if err != nil {
		return false, err
	}
	inspector := s.inspectors[s.rng.IntN(len(s.inspectors))]
	in, err := s.q.CreateInspection(ctx, gen.CreateInspectionParams{
		WorkOrderID: woID, Stage: stage, Attempt: int32(attempt), TemplateID: list.TemplateID, //nolint:gosec // attempt ≤ 3
		InspectorID: inspector, InspectedOn: day,
	})
	if err != nil {
		return false, err
	}
	if err := s.q.CreateInspectionItems(ctx, in.ID); err != nil {
		return false, err
	}
	items := make([]domain.Item, len(list.Criteria))
	ratings := make([]domain.Rating, len(list.Criteria))
	for i, cr := range list.Criteria {
		r := s.rate(cr, c.Quality)
		ratings[i] = r
		items[i] = domain.Item{Weight: int(cr.Weight), Critical: cr.IsCritical, Rating: r}
		gr := gen.Rating(r)
		if _, err := s.q.SetItemRating(ctx, gen.SetItemRatingParams{InspectionID: in.ID, CriterionID: cr.ID, Rating: &gr}); err != nil {
			return false, err
		}
	}
	res := domain.Evaluate(items)
	var bad []int
	if !res.Passed {
		// Every failed inspection carries at least one finding (the submit rule):
		// one per non-compliant item, else one on the weakest item.
		for i, r := range ratings {
			if r == domain.RatingNonCompliant {
				bad = append(bad, i)
			}
		}
		if len(bad) == 0 {
			bad = []int{weakest(ratings)}
		}
	} else if s.chance(0.2) {
		// A pass can still carry a minor finding on a partly compliant item.
		for i, r := range ratings {
			if r == domain.RatingPartial {
				bad = append(bad, i)
				break
			}
		}
	}
	for _, i := range bad {
		cr := list.Criteria[i]
		critical := cr.IsCritical && ratings[i] == domain.RatingNonCompliant
		if err := s.finding(ctx, woID, in.ID, cr, day, inspector, c, critical); err != nil {
			return false, err
		}
	}
	// Where the inspector was: near the asset, a few far away.
	var gLat, gLng *float64
	if p, ok := s.woPins[woID]; ok && s.chance(0.9) {
		spread := 0.0006 // ~60 m
		if s.chance(0.07) {
			spread = 0.012 // ~1 km: shows as "far from the location"
		}
		la := math.Round((p.Lat+(s.rng.Float64()-0.5)*spread)*1e6) / 1e6
		lo := math.Round((p.Lng+(s.rng.Float64()-0.5)*spread)*1e6) / 1e6
		acc := float32(5 + s.rng.IntN(25))
		if err := s.q.SetInspectionLocation(ctx, gen.SetInspectionLocationParams{ID: in.ID, Lat: &la, Lng: &lo, Accuracy: &acc}); err != nil {
			return false, err
		}
		gLat, gLng = &la, &lo
	}
	score, passed := res.Score, res.Passed
	if err := s.q.SubmitInspection(ctx, gen.SubmitInspectionParams{
		ID: in.ID, Score: &score, Passed: &passed, CriticalFailed: res.CriticalFailed,
	}); err != nil {
		return false, err
	}
	s.inspections++
	if err := s.signOff(ctx, woID, in.ID, inspector, c, day, gLat, gLng); err != nil {
		return false, err
	}
	// Now and then the inspector reports a near miss, rarely an injury;
	// weaker contractors have more.
	risk := 1.6 - c.Quality
	switch {
	case stage == gen.InspectionStageDuring && s.chance(0.025*risk):
		err = s.incident(ctx, woID, in.ID, stage, day, inspector, gen.IncidentKindLta)
	case s.chance(tern(stage == gen.InspectionStageDuring, 0.12, 0.04) * risk):
		err = s.incident(ctx, woID, in.ID, stage, day, inspector, gen.IncidentKindNearMiss)
	}
	if err != nil {
		return false, err
	}
	return passed, nil
}

func tern[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

// Demo near misses and lost-time accidents, as inspectors would describe them.
var nearMisses = []struct{ event, desc, sev, like string }{
	{"struck_by", "سقط مفتاح ربط من السقالة على بعد متر من فني يعمل في الأسفل", "serious", "possible"},
	{"slip_trip", "أرضية غرفة المضخات مبللة بتسرب ماء دون علامة تحذير", "minor", "likely"},
	{"electric", "لوحة كهربائية مفتوحة دون عزل أثناء العمل على الدائرة المجاورة", "major", "possible"},
	{"fall_height", "فني يعمل على سطح المبنى دون حزام أمان قرب الحافة", "major", "likely"},
	{"heat", "فني ظهرت عليه علامات إجهاد حراري وقت الظهيرة فأُوقف وأُعطي ماء وظلاً", "serious", "likely"},
	{"manual_handling", "رفع ضاغط ثقيل يدوياً دون رافعة", "minor", "possible"},
	{"vehicle", "رافعة شوكية تحركت للخلف دون منبّه صوتي قرب المشاة", "serious", "unlikely"},
}

var injuries = []struct{ event, desc, injury, body, treat string }{
	{"cut", "جرح في اليد أثناء فك غطاء معدني حاد دون قفازات", "cut", "hand", "first_aid"},
	{"slip_trip", "تعثّر فني بكابل على الأرض وأصيب في الكاحل", "sprain", "leg", "transfer"},
	{"burn", "حرق في الذراع من أنبوب ساخن لم يُعزل", "burn", "arm", "transfer"},
}

// Lost-time accidents where nobody was hurt: the work stopped.
var lostTime = []struct{ event, desc string }{
	{"fire", "تماس في لوحة توزيع أدى إلى دخان وإخلاء الموقع ساعتين حتى فحص الدفاع المدني"},
	{"vehicle", "اصطدام رافعة بمظلة أوقف العمل في المنطقة بقية الوردية"},
}

var witnessNames = []string{"عبدالله الزهراني", "محمد الغامدي", "خالد العمري", "ياسر الحربي", "سعد الدوسري"}

func (s *seeder) witnesses(ctx context.Context, id int64) error {
	for i := range s.rng.IntN(3) {
		phone := ""
		if s.chance(0.7) {
			phone = fmt.Sprintf("05%08d", s.rng.IntN(100000000))
		}
		if err := s.q.AddIncidentWitness(ctx, gen.AddIncidentWitnessParams{
			IncidentID: id, Pos: int32(i + 1), Name: witnessNames[s.rng.IntN(len(witnessNames))], Phone: phone, //nolint:gosec // small
		}); err != nil {
			return err
		}
	}
	return nil
}

var factorSets = [][]string{{"ppe"}, {"housekeeping"}, {"procedure", "supervision"}, {"permit"}, {"environment"}, {"training", "ppe"}}

func (s *seeder) incident(ctx context.Context, woID, inID int64, stage gen.InspectionStage, day time.Time, by int64, kind gen.IncidentKind) error {
	at := day.Add(time.Duration(8+s.rng.IntN(8))*time.Hour + time.Duration(s.rng.IntN(60))*time.Minute - 3*time.Hour) // Riyadh working hours
	wo, err := s.q.GetWorkOrder(ctx, woID)
	if err != nil {
		return err
	}
	sys := wo.SystemID
	p := gen.CreateIncidentParams{
		WorkOrderID: &woID, InspectionID: &inID, Stage: &stage, Kind: kind, OccurredAt: at,
		SiteID: wo.SiteID, SystemID: &sys, ContractorID: wo.ContractorID, Location: wo.Location,
		WorkStopped: s.chance(0.6), Factors: factorSets[s.rng.IntN(len(factorSets))], ReportedBy: &by,
		ImmediateAction: "أُوقف العمل وأُزيل مصدر الخطر وأُبلغ مشرف المقاول",
	}
	switch {
	case kind == gen.IncidentKindLta && s.chance(0.25):
		x := lostTime[s.rng.IntN(len(lostTime))]
		p.EventType, p.Description, p.WorkStopped = x.event, x.desc, true
	case kind == gen.IncidentKindLta:
		x := injuries[s.rng.IntN(len(injuries))]
		days := int32(1 + s.rng.IntN(6)) //nolint:gosec // small
		p.EventType, p.Description, p.InjuryType, p.BodyPart, p.Treatment = x.event, x.desc, x.injury, x.body, x.treat
		p.HasInjury, p.PersonName, p.Employer, p.JobTitle, p.DaysLost = true, repNames[s.rng.IntN(len(repNames))], "contractor", "فني صيانة", &days
		p.PersonPhone = fmt.Sprintf("05%08d", s.rng.IntN(100000000))
		p.WorkStopped = true
	default:
		x := nearMisses[s.rng.IntN(len(nearMisses))]
		p.EventType, p.Description, p.PotentialSeverity, p.Likelihood = x.event, x.desc, x.sev, x.like
		p.Risk = domain.IncidentRisk(x.sev, x.like)
	}
	n, err := s.q.CreateIncident(ctx, p)
	if err != nil {
		return err
	}
	if err := s.witnesses(ctx, n.ID); err != nil {
		return err
	}
	if kind == gen.IncidentKindLta && s.chance(0.5) {
		d := day
		if _, err := s.q.CreateExternalReport(ctx, gen.CreateExternalReportParams{
			IncidentID: n.ID, Issuer: []string{"civil_defense", "red_crescent", "police"}[s.rng.IntN(3)],
			ReportNo: fmt.Sprintf("%d/%d", 1400+s.rng.IntN(600), day.Year()), ReportDate: &d, CreatedBy: &by,
		}); err != nil {
			return err
		}
	}
	s.incidents++
	// Older reports are closed; recent ones are still open.
	status := "open"
	if age := s.today.Sub(day).Hours() / 24; age > 30 || (age > 7 && s.chance(0.5)) {
		status = "closed"
	}
	_, err = s.tx.Exec(ctx, `UPDATE incidents SET status = $2::incident_status, created_at = $3, updated_at = $3,
		closure_note = CASE WHEN $2 = 'closed' THEN 'نُفذت التوعية وأُضيف البند لاجتماع السلامة الصباحي' ELSE '' END,
		closed_at = CASE WHEN $2 = 'closed' THEN $3::timestamptz + interval '5 days' END,
		closed_by = CASE WHEN $2 = 'closed' THEN $4::bigint END
		WHERE id = $1`, n.ID, status, at.Add(time.Hour), s.admin.ID)
	return err
}

var repNames = []string{"سالم العتيبي", "مازن الحربي", "هاني الشمري", "فيصل القرني", "بدر السبيعي", "عادل المطيري"}

var absentReasons = []string{"غادر الموقع قبل انتهاء الفحص", "لم يحضر ممثل المقاول في الموعد", "الفحص بعد ساعات العمل الرسمية"}

// signOff signs a submitted inspection as the app would: the inspector, and
// the contractor's representative on site or recorded as absent.
func (s *seeder) signOff(ctx context.Context, woID, inID, inspector int64, c contractor, day time.Time, lat, lng *float64) error {
	at := time.Date(day.Year(), day.Month(), day.Day(), 9+s.rng.IntN(7), s.rng.IntN(60), s.rng.IntN(60), 0, dates.Riyadh)
	method := []string{domain.MethodDrawn, domain.MethodDrawn, domain.MethodTyped}[s.rng.IntN(3)]
	if inspector == s.inspectors[0] {
		method = domain.MethodSaved // the one with a saved signature
	}
	if _, err := s.sign(ctx, woID, &inID, domain.SignInspector, method, s.names[inspector], &inspector, at, lat, lng); err != nil {
		return err
	}
	switch r := s.rng.Float64(); {
	case r < 0.75: // on site
		_, err := s.sign(ctx, woID, &inID, domain.SignContractorRep, domain.MethodDrawn, repNames[s.rng.IntN(len(repNames))], nil, at.Add(2*time.Minute), lat, lng)
		return err
	default:
		return s.q.SetRepAbsentReason(ctx, gen.SetRepAbsentReasonParams{ID: inID, RepAbsentReason: absentReasons[s.rng.IntN(len(absentReasons))]})
	}
}

func (s *seeder) sign(ctx context.Context, woID int64, inID *int64, purpose, method, name string, user *int64, at time.Time, lat, lng *float64) (gen.Signature, error) {
	img := signatureImage(s.rng, 5+s.rng.IntN(4))
	sig, err := web.SeedSignature(ctx, s.q, s.store, s.key, woID, inID, purpose, method, name, user, img, at, lat, lng)
	if err != nil {
		return sig, err
	}
	s.signFiles = append(s.signFiles, sig.ImageKey)
	s.signatures++
	return sig, nil
}

// signatureImage draws a plausible handwritten flourish as a PNG.
func signatureImage(rng *rand.Rand, loops int) []byte {
	const w, h = 420, 140
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	ink := color.NRGBA{R: 0x4C, G: 0x4F, B: 0x53, A: 0xFF}
	dot := func(x, y float64) {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				img.SetNRGBA(int(x)+dx, int(y)+dy, ink)
			}
		}
	}
	a1, a2 := 18+rng.Float64()*14, 10+rng.Float64()*10
	f1, f2 := 0.9+rng.Float64()*0.6, 2.2+rng.Float64()*1.4
	for i := 0; i <= 4000; i++ {
		t := float64(i) / 4000
		x := 30 + t*(w-60) + 14*math.Sin(t*float64(loops)*2*math.Pi)
		y := h/2 + a1*math.Sin(t*float64(loops)*f1*math.Pi) + a2*math.Cos(t*float64(loops)*f2*math.Pi)
		dot(x, y)
	}
	for i := 0; i <= 600; i++ { // underline flourish
		t := float64(i) / 600
		dot(60+t*(w-140), h-24+6*math.Sin(t*math.Pi))
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// weakest returns the index of the lowest-rated applicable item.
func weakest(ratings []domain.Rating) int {
	idx, worst := 0, 2.0
	for i, r := range ratings {
		if f, ok := r.Factor(); ok && f < worst {
			idx, worst = i, f
		}
	}
	return idx
}

func (s *seeder) finding(ctx context.Context, woID, inID int64, cr gen.TemplateCriterion, day time.Time, by int64, c contractor, critical bool) error {
	var ref string
	if err := s.tx.QueryRow(ctx, "SELECT ref FROM work_orders WHERE id = $1", woID).Scan(&ref); err != nil {
		return err
	}
	text, ok := findingText[cr.Label]
	if !ok {
		text = [2]string{"عدم مطابقة في بند: " + cr.Label, "معالجة الملاحظة وإبلاغ المدقق لإعادة التحقق"}
	}
	severity := gen.FindingSeverityNormal
	if critical {
		severity = gen.FindingSeverityCritical
	}
	due := day.AddDate(0, 0, 7)
	if critical {
		due = day.AddDate(0, 0, 2)
	}
	f, err := s.q.CreateFinding(ctx, gen.CreateFindingParams{
		WorkOrderID: woID, InspectionID: &inID, CriterionID: &cr.ID, Severity: severity,
		Description: text[0], CorrectiveAction: text[1], Owner: c.Name, DueDate: &due, CreatedBy: &by,
	})
	if err != nil {
		return err
	}
	s.findings++
	// Some critical findings are documented with a محضر إثبات حالة.
	if critical && s.chance(0.35) {
		if err := s.record(ctx, woID, f, day, by); err != nil {
			return err
		}
	}
	// Older findings are mostly closed; recent ones are still being worked on.
	age := int(s.today.Sub(day).Hours() / 24)
	switch {
	case age > 30 && s.chance(0.8), age > 10 && s.chance(0.45):
		if err := s.q.CloseFinding(ctx, gen.CloseFindingParams{ID: f.ID, ClosureNote: "تم التحقق من تنفيذ الإجراء التصحيحي في الموقع", ClosedBy: &by}); err != nil {
			return err
		}
		closed := minDate(day.AddDate(0, 0, 1+s.rng.IntN(9)), s.today).Add(10 * time.Hour)
		_, err = s.tx.Exec(ctx, "UPDATE findings SET closed_at = $2, created_at = $3, updated_at = $2 WHERE id = $1", f.ID, closed, day.Add(9*time.Hour))
	case s.chance(0.3):
		_, err = s.q.UpdateFinding(ctx, gen.UpdateFindingParams{
			ID: f.ID, Description: f.Description, CorrectiveAction: f.CorrectiveAction, Owner: f.Owner,
			DueDate: f.DueDate, Severity: f.Severity, Status: gen.FindingStatusInProgress,
		})
	}
	return err
}

// finish sets the status the app would reach: "completed" once the work is
// done, then the acceptance rule decides.
func (s *seeder) finish(ctx context.Context, woID int64, done bool) error {
	if done {
		if err := s.q.SetWorkOrderStatus(ctx, gen.SetWorkOrderStatusParams{ID: woID, Status: gen.WoStatusCompleted}); err != nil {
			return err
		}
	}
	f, err := s.q.AcceptanceFacts(ctx, woID)
	if err != nil {
		return err
	}
	next := domain.NextWOStatus(domain.AcceptanceInput{
		Current: domain.WOStatus(f.Status), HasSubmittedAfter: f.HasSubmittedAfter, LatestAfterPassed: f.LatestAfterPassed,
		OpenFindings: int(f.OpenFindings), HasSubmittedWork: f.HasSubmitted,
	})
	if err := s.q.SetWorkOrderStatus(ctx, gen.SetWorkOrderStatusParams{ID: woID, Status: gen.WoStatus(next)}); err != nil {
		return err
	}
	// Quality management approves about half of the accepted work orders.
	if next != domain.WOAccepted || !s.chance(0.5) {
		return nil
	}
	var last time.Time
	if err := s.tx.QueryRow(ctx, "SELECT max(inspected_on) FROM inspections WHERE work_order_id = $1", woID).Scan(&last); err != nil {
		return err
	}
	at := time.Date(last.Year(), last.Month(), last.Day(), 12+s.rng.IntN(5), s.rng.IntN(60), 0, 0, dates.Riyadh).AddDate(0, 0, 1+s.rng.IntN(3))
	if at.After(time.Now()) {
		at = time.Now().Add(-time.Hour)
	}
	_, err = s.sign(ctx, woID, nil, domain.SignQualityApproval, domain.MethodTyped, s.admin.Name, &s.admin.ID, at, nil, nil)
	return err
}

// assign books an inspection: half go to an inspector (who is notified),
// the rest wait in the pool.
func (s *seeder) assign(ctx context.Context, woID int64, stage gen.InspectionStage, due time.Time, reason gen.AssignmentReason) error {
	id := s.inspectors[s.rng.IntN(len(s.inspectors))] // the supervisor always names the inspector
	who := &id
	a, err := s.q.CreateAssignment(ctx, gen.CreateAssignmentParams{
		WorkOrderID: woID, Stage: stage, AssigneeID: who, DueDate: &due, Reason: reason,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var ref string
	if err := s.tx.QueryRow(ctx, "SELECT ref FROM work_orders WHERE id = $1", woID).Scan(&ref); err != nil {
		return err
	}
	kind := "assigned"
	if reason == gen.AssignmentReasonReinspection {
		kind = "reinspection"
	}
	s.note(ctx, *who, kind, map[string]string{"ref": ref, "stage": string(a.Stage), "due": dates.DMY(due)}, "/work-orders/"+strconv.FormatInt(woID, 10))
	return nil
}

// note adds an in-app notification for the demo.
func (s *seeder) note(ctx context.Context, user int64, kind string, params map[string]string, link string) {
	b, _ := json.Marshal(params)
	_ = s.q.CreateNotification(ctx, gen.CreateNotificationParams{UserID: user, Kind: kind, Params: b, Link: link})
}

var recordReservations = []string{"", "", "العامل كان يستخدم الحزام قبل وصول المدقق بدقائق", "المواد معتمدة من الاستشاري وسنرفق الاعتماد"}

var refusedReasons = []string{"رفض ممثل المقاول التوقيع دون إبداء سبب", "طلب الرجوع إلى مدير المشروع قبل التوقيع"}

// record drafts a محضر from a critical finding; most are signed, a few stay
// drafts, and sometimes the representative refuses to sign.
func (s *seeder) record(ctx context.Context, woID int64, f gen.Finding, day time.Time, by int64) error {
	var siteID int64
	var conID *int64
	var location string
	if err := s.tx.QueryRow(ctx, "SELECT site_id, contractor_id, location FROM work_orders WHERE id = $1", woID).Scan(&siteID, &conID, &location); err != nil {
		return err
	}
	typ := "safety"
	if s.chance(0.4) {
		typ = []string{"workmanship", "materials", "no_permit"}[s.rng.IntN(3)]
	}
	at := time.Date(day.Year(), day.Month(), day.Day(), 10+s.rng.IntN(5), s.rng.IntN(60), 0, 0, dates.Riyadh)
	rec, err := s.q.CreateRecord(ctx, gen.CreateRecordParams{
		WorkOrderID: woID, FindingID: &f.ID, SiteID: siteID, Location: location, ContractorID: conID, OccurredAt: at,
		ViolationType: typ, Description: f.Description, ActionRequired: f.CorrectiveAction, CreatedBy: &by,
	})
	if err != nil {
		return err
	}
	if _, err := s.tx.Exec(ctx, "UPDATE violation_records SET created_at = $2, updated_at = $2 WHERE id = $1", rec.ID, at); err != nil {
		return err
	}
	for i := range s.rng.IntN(3) {
		if err := s.q.AddRecordWitness(ctx, gen.AddRecordWitnessParams{
			RecordID: rec.ID, Pos: int32(i + 1), Name: witnessNames[s.rng.IntN(len(witnessNames))], Phone: fmt.Sprintf("05%08d", s.rng.IntN(100000000)), //nolint:gosec // small
		}); err != nil {
			return err
		}
	}
	s.records++
	if s.today.Sub(day) < 48*time.Hour && s.chance(0.5) {
		return nil // still a draft
	}
	isig, err := web.SeedRecordSignature(ctx, s.q, s.store, s.key, woID, rec.ID, domain.SignRecordInspector, domain.MethodDrawn,
		s.names[by], "", "", &by, signatureImage(s.rng, 6), at.Add(20*time.Minute))
	if err != nil {
		return err
	}
	s.signFiles = append(s.signFiles, isig.ImageKey)
	refused := ""
	if s.chance(0.2) {
		refused = refusedReasons[s.rng.IntN(len(refusedReasons))]
	} else {
		rsig, err := web.SeedRecordSignature(ctx, s.q, s.store, s.key, woID, rec.ID, domain.SignRecordRep, domain.MethodDrawn,
			repNames[s.rng.IntN(len(repNames))], recordReservations[s.rng.IntN(len(recordReservations))], isig.ContentHash, nil, signatureImage(s.rng, 5), at.Add(23*time.Minute))
		if err != nil {
			return err
		}
		s.signFiles = append(s.signFiles, rsig.ImageKey)
	}
	if err := s.q.SignRecord(ctx, gen.SignRecordParams{ID: rec.ID, RepRefusedReason: refused}); err != nil {
		return err
	}
	_, err = s.tx.Exec(ctx, "UPDATE violation_records SET signed_at = $2 WHERE id = $1", rec.ID, at.Add(25*time.Minute))
	return err
}
