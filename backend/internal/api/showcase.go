package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"petgps/internal/security"
)

// SeedShowcase popula o banco de DESENVOLVIMENTO com uma operação fictícia de ~4 meses
// (parceiros, tutores, animais, tags, assinaturas, pagamentos, comissões, leituras e localizações),
// para visualizar dashboards e painéis. Todos os nomes, e-mails e telefones são inventados
// (domínio .test). Nunca execute em produção — o comando recusa APP_ENV=production.
func (s *Server) SeedShowcase(ctx context.Context) error {
	var exists bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email LIKE '%@showcase.petgps.test')`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return errors.New("dados de vitrine já existem")
	}
	r := rand.New(rand.NewSource(2026))
	now := s.Now()
	ago := func(d float64) time.Time { return now.Add(-time.Duration(d * 24 * float64(time.Hour))) }
	pick := func(xs []string) string { return xs[r.Intn(len(xs))] }

	hash, err := security.HashPassword(DemoPassword)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// ---------------------------------------------------------------- Planos
	type plan struct {
		id                 string
		amount, freq, comm int
	}
	plans := map[string]plan{}
	rows, err := tx.Query(ctx, `SELECT code, id, amount_cents, billing_frequency, commitment_months FROM subscription_plans WHERE code IN ('mensal','trimestral','anual')`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var code string
		var p plan
		if err := rows.Scan(&code, &p.id, &p.amount, &p.freq, &p.comm); err != nil {
			rows.Close()
			return err
		}
		plans[code] = p
	}
	rows.Close()
	if len(plans) < 3 {
		return errors.New("planos padrão não encontrados")
	}

	// ---------------------------------------------------------------- Parceiros
	type partner struct {
		id, name, city, uf string
		lat, lng           float64
		setup, rec         float64
		weight             int
	}
	partners := []partner{
		{name: "Clínica Veterinária Vida Animal", city: "São Paulo", uf: "SP", lat: -23.5613, lng: -46.6565, setup: 30, rec: 10, weight: 9},
		{name: "Hospital Veterinário Bicho Feliz", city: "Campinas", uf: "SP", lat: -22.9056, lng: -47.0608, setup: 30, rec: 10, weight: 7},
		{name: "Pet Shop Patas & Cia", city: "Curitiba", uf: "PR", lat: -25.4372, lng: -49.2700, setup: 25, rec: 5, weight: 5},
		{name: "Clínica Amigo Fiel", city: "Belo Horizonte", uf: "MG", lat: -19.9245, lng: -43.9352, setup: 30, rec: 10, weight: 4},
		{name: "VetCare Barra", city: "Rio de Janeiro", uf: "RJ", lat: -23.0004, lng: -43.3659, setup: 30, rec: 8, weight: 3},
		{name: "Clínica Quatro Patas", city: "Porto Alegre", uf: "RS", lat: -30.0346, lng: -51.2177, setup: 20, rec: 5, weight: 2},
	}
	for i := range partners {
		p := &partners[i]
		ref := strings.ToUpper(strings.ReplaceAll(strings.Fields(p.name)[len(strings.Fields(p.name))-1], "&", ""))
		if len(ref) > 8 {
			ref = ref[:8]
		}
		ref = fmt.Sprintf("%s%02d", ref, i+1)
		if err := tx.QueryRow(ctx, `INSERT INTO partners(name, kind, email, phone, city, state, referral_code, commission_setup_percent, commission_recurring_percent, commission_recurring_months, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,12,$10) RETURNING id`,
			p.name, map[bool]string{true: "PETSHOP", false: "CLINIC"}[strings.HasPrefix(p.name, "Pet")], fmt.Sprintf("contato%d@showcase.petgps.test", i+1),
			fmt.Sprintf("55119%08d", 10000000+i), p.city, p.uf, ref, p.setup, p.rec, ago(150-float64(i*12))).Scan(&p.id); err != nil {
			return err
		}
		var staff string
		if err := tx.QueryRow(ctx, `INSERT INTO users(email, name, password_hash, role, email_verified_at, terms_accepted_at, created_at)
			VALUES ($1,$2,$3,'PARTNER_ADMIN',now(),now(),$4) RETURNING id`,
			fmt.Sprintf("equipe%d@showcase.petgps.test", i+1), "Equipe "+p.name, hash, ago(150-float64(i*12))).Scan(&staff); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO partner_users(user_id, partner_id) VALUES ($1,$2)`, staff, p.id); err != nil {
			return err
		}
	}

	// ---------------------------------------------------------------- Estoque de tags
	type stockTag struct{ id, code string }
	stock := map[string][]stockTag{}
	mkBatch := func(label string, n int, partnerID *string, when time.Time) error {
		var batch string
		if err := tx.QueryRow(ctx, `INSERT INTO tag_batches(label, quantity, partner_id, created_at) VALUES ($1,$2,$3,$4) RETURNING id`, label, n, partnerID, when).Scan(&batch); err != nil {
			return err
		}
		tags, err := s.createTags(ctx, tx, n, batch, partnerID, nil, nil, nil)
		if err != nil {
			return err
		}
		key := ""
		if partnerID != nil {
			key = *partnerID
		}
		for _, t := range tags {
			stock[key] = append(stock[key], stockTag{t.ID, t.Code})
		}
		_, err = tx.Exec(ctx, `UPDATE nfc_tags SET created_at=$2::timestamptz, manufactured_at=($2::timestamptz)::date WHERE batch_id=$1`, batch, when)
		return err
	}
	for i := range partners {
		p := &partners[i]
		if err := mkBatch(fmt.Sprintf("Lote %s", p.city), 10+p.weight*6, &p.id, ago(140-float64(i*10))); err != nil {
			return err
		}
	}
	if err := mkBatch("Estoque central — lote dez/2026", 120, nil, ago(20)); err != nil {
		return err
	}

	// ---------------------------------------------------------------- Tutores, animais, tags, assinaturas
	first := []string{"Ana", "Bruno", "Carla", "Diego", "Eduarda", "Felipe", "Gabriela", "Henrique", "Isabela", "João", "Karina", "Lucas", "Mariana", "Nicolas", "Olívia", "Pedro", "Rafaela", "Samuel", "Tatiana", "Vinícius", "Yasmin", "Lívia", "Caio", "Beatriz", "Rodrigo", "Helena", "Murilo", "Lorena", "Gustavo", "Sofia"}
	last := []string{"Almeida", "Barbosa", "Cardoso", "Duarte", "Esteves", "Ferraz", "Gomes", "Holanda", "Lacerda", "Moreira", "Nogueira", "Pacheco", "Queiroz", "Ribeiro", "Siqueira", "Teixeira", "Vasconcelos", "Xavier"}
	dogNames := []string{"Thor", "Mel", "Bob", "Luna", "Pipoca", "Max", "Nina", "Toby", "Bela", "Fred", "Amora", "Zeus", "Lola", "Paçoca", "Bidu", "Maya", "Chico", "Jade", "Rex", "Frida"}
	catNames := []string{"Mingau", "Frajola", "Mia", "Simba", "Nala", "Tom", "Lua", "Félix", "Pantera", "Bolinha"}
	femaleNames := map[string]bool{"Mel": true, "Luna": true, "Pipoca": true, "Nina": true, "Bela": true, "Amora": true, "Lola": true,
		"Paçoca": true, "Maya": true, "Jade": true, "Frida": true, "Mia": true, "Nala": true, "Lua": true, "Pantera": true, "Bolinha": true}
	dogBreeds := []string{"SRD", "Golden Retriever", "Shih Tzu", "Labrador", "Poodle", "Border Collie", "Spitz Alemão", "Yorkshire", "Bulldog Francês", "Beagle"}
	catBreeds := []string{"SRD", "Siamês", "Persa", "Maine Coon"}
	colors := []string{"caramelo", "preto", "branco", "tigrado", "dourado", "cinza", "malhado", "marrom"}
	behaviors := []string{"Dócil, mas assustado com barulho.", "Muito brincalhão, adora pessoas.", "Desconfiado com estranhos — aproxime-se devagar.", "Calmo e obediente.", ""}
	medical := []string{"", "", "", "Alérgico a frango.", "Toma medicação para o coração duas vezes ao dia.", "Cardíaco — evite esforço."}

	type pet struct {
		id, owner, name, tagID string
		partner                *string
		lat, lng               float64
		activated              time.Time
		status                 string
	}
	var pets []pet
	weights := 0
	for _, p := range partners {
		weights += p.weight
	}
	pickPartner := func() *partner {
		if r.Float64() < 0.22 { // venda direta
			return nil
		}
		x := r.Intn(weights)
		for i := range partners {
			if x < partners[i].weight {
				return &partners[i]
			}
			x -= partners[i].weight
		}
		return &partners[0]
	}
	const customers = 84
	for c := 0; c < customers; c++ {
		// crescimento acelerando nos últimos meses
		created := ago(125 * math.Pow(r.Float64(), 1.6))
		fn, ln := pick(first), pick(last)
		name := fn + " " + ln
		email := fmt.Sprintf("%s.%s%d@showcase.petgps.test", strings.ToLower(asciiFold(fn)), strings.ToLower(asciiFold(ln)), c)
		par := pickPartner()
		var parID *string
		lat, lng := -23.5505, -46.6333
		if par != nil {
			parID = &par.id
			lat, lng = par.lat, par.lng
		}
		var uid string
		if err := tx.QueryRow(ctx, `INSERT INTO users(email, name, password_hash, role, phone, email_verified_at, terms_accepted_at, terms_version, origin_partner_id, created_at)
			VALUES ($1,$2,$3,'CUSTOMER',$4,$5,$5,'2026-12-01',$6,$5) RETURNING id`,
			email, name, hash, fmt.Sprintf("55119%08d", 20000000+c), created, parID).Scan(&uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO notification_preferences(user_id) VALUES ($1)`, uid); err != nil {
			return err
		}
		npets := 1
		if r.Float64() < 0.2 {
			npets = 2
		}
		for k := 0; k < npets; k++ {
			species, nm, breed := "DOG", pick(dogNames), pick(dogBreeds)
			if r.Float64() < 0.25 {
				species, nm, breed = "CAT", pick(catNames), pick(catBreeds)
			}
			sex := "MALE"
			if femaleNames[nm] {
				sex = "FEMALE"
			}
			med, beh, msg := pick(medical), pick(behaviors), "Estou perdido? Minha família quer me encontrar!"
			if sex == "FEMALE" {
				med, beh, msg = feminize(med), feminize(beh), feminize(msg)
			}
			phone := fmt.Sprintf("55119%08d", 20000000+c)
			in := petIn{Name: nm, Species: species, Breed: &breed, Sex: sex, Color: ptr(pick(colors)), Profile: petProfileIn{
				Behavior: beh, MedicalInfo: med, MedicalInfoPublic: med != "", MedicalCritical: strings.Contains(med, "Alérg") || strings.Contains(med, "Cardí"),
				PublicMessage: msg, ContactPhone: &phone, ShowWhatsApp: true}}
			pid, err := s.insertPet(ctx, tx, uid, parID, in)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE pets SET created_at=$2, birth_date=$3 WHERE id=$1`, pid, created, created.AddDate(-1-r.Intn(9), -r.Intn(11), 0)); err != nil {
				return err
			}
			pt := pet{id: pid, owner: uid, name: nm, partner: parID, lat: lat, lng: lng, status: "ACTIVE"}
			// tag ativada (de 85% dos animais), do estoque do parceiro quando houver
			if r.Float64() < 0.86 {
				key := ""
				if parID != nil {
					key = *parID
				}
				if len(stock[key]) == 0 {
					key = ""
				}
				t := stock[key][0]
				stock[key] = stock[key][1:]
				act := created.Add(time.Duration(r.Intn(72)) * time.Hour)
				if act.After(now) {
					act = now.Add(-time.Hour)
				}
				if _, err := tx.Exec(ctx, `UPDATE nfc_tags SET status='ACTIVE', pet_id=$2, owner_id=$3, activated_at=$4, updated_at=$4 WHERE id=$1`, t.id, pid, uid, act); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `INSERT INTO tag_activations(tag_id, pet_id, owner_id, actor_id, partner_id, action, created_at) VALUES ($1,$2,$3,$3,$4,'ACTIVATED',$5)`, t.id, pid, uid, parID, act); err != nil {
					return err
				}
				pt.tagID, pt.activated = t.id, act
			}
			pets = append(pets, pt)
		}

		// assinatura (72% dos tutores)
		if r.Float64() > 0.72 {
			continue
		}
		code := "anual"
		switch x := r.Float64(); {
		case x < 0.30:
			code = "mensal"
		case x < 0.50:
			code = "trimestral"
		}
		pl := plans[code]
		start := created.Add(time.Duration(2+r.Intn(48)) * time.Hour)
		if start.After(now) {
			start = now.Add(-30 * time.Minute)
		}
		status := "AUTHORIZED"
		var cancelled *time.Time
		switch x := r.Float64(); {
		case x < 0.09:
			status = "CANCELLED"
			t := start.Add(time.Duration(20+r.Intn(60)) * 24 * time.Hour)
			if t.After(now) {
				t = now.Add(-24 * time.Hour)
			}
			cancelled = &t
		case x < 0.13:
			status = "PAUSED"
		case x < 0.18:
			status = "PENDING"
		}
		var commitEnds *time.Time
		if pl.comm > 0 && status != "PENDING" {
			t := start.AddDate(0, pl.comm, 0)
			commitEnds = &t
		}
		var subID string
		var started *time.Time
		if status != "PENDING" {
			started = &start
		}
		if err := tx.QueryRow(ctx, `WITH n AS (SELECT gen_random_uuid() AS id)
			INSERT INTO subscriptions(id, user_id, plan_id, partner_id, status, external_reference, mp_preapproval_id, amount_cents, billing_frequency, billing_frequency_type,
			  commitment_months, max_pets, setup_fee_cents, setup_fee_paid_at, started_at, commitment_ends_at, cancelled_at, created_at, updated_at)
			SELECT n.id, $1, $2, $3, $4, 'sub:'||n.id, 'showcase-'||left(n.id::text, 8), $5, $6, 'months', $7, 1, 5000, $8, $8, $9, $10, $11, $11 FROM n RETURNING id`,
			uid, pl.id, parID, status, pl.amount, pl.freq, pl.comm, started, commitEnds, cancelled, start.Add(-10*time.Minute)).Scan(&subID); err != nil {
			return err
		}
		if status == "PENDING" {
			continue
		}
		// pagamentos: adesão + ciclos até hoje (ou até o cancelamento/pausa)
		type payment struct {
			kind   string
			amount int
			when   time.Time
			status string
		}
		pays := []payment{{"SETUP_FEE", 5000, start, "APPROVED"}}
		end := now
		if cancelled != nil {
			end = *cancelled
		}
		if status == "PAUSED" {
			end = start.AddDate(0, 2, 0)
		}
		var next time.Time
		for t := start; !t.After(end); t = t.AddDate(0, pl.freq, 0) {
			st := "APPROVED"
			if r.Float64() < 0.04 {
				st = "REJECTED"
			}
			pays = append(pays, payment{"SUBSCRIPTION", pl.amount, t.Add(time.Duration(r.Intn(5)) * time.Hour), st})
			next = t.AddDate(0, pl.freq, 0)
		}
		if status == "AUTHORIZED" {
			if _, err := tx.Exec(ctx, `UPDATE subscriptions SET next_billing_at=$2 WHERE id=$1`, subID, next); err != nil {
				return err
			}
		}
		for i, py := range pays {
			var paid *time.Time
			if py.status == "APPROVED" {
				paid = &py.when
			}
			var payID string
			if err := tx.QueryRow(ctx, `INSERT INTO payments(user_id, subscription_id, kind, provider_payment_id, status, status_detail, amount_cents, paid_at, created_at, updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9) RETURNING id`,
				uid, subID, py.kind, fmt.Sprintf("showcase-%s-%d", subID[:8], i), py.status,
				map[string]string{"APPROVED": "accredited", "REJECTED": "cc_rejected_insufficient_amount"}[py.status], py.amount, paid, py.when).Scan(&payID); err != nil {
				return err
			}
			if parID == nil || py.status != "APPROVED" {
				continue
			}
			rate := par.setup
			if py.kind == "SUBSCRIPTION" {
				rate = par.rec
			}
			var saleID string
			if err := tx.QueryRow(ctx, `INSERT INTO partner_sales(partner_id, customer_id, subscription_id, payment_id, kind, amount_cents, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
				*parID, uid, subID, payID, py.kind, py.amount, py.when).Scan(&saleID); err != nil {
				return err
			}
			period := py.when.In(brTZ).Format("2006-01")
			cst := "PENDING"
			var paidAt *time.Time
			switch {
			case period < now.AddDate(0, -1, 0).In(brTZ).Format("2006-01"):
				cst, paidAt = "PAID", ptrTime(py.when.AddDate(0, 1, 5))
			case period < now.In(brTZ).Format("2006-01"):
				cst = "APPROVED"
			}
			if _, err := tx.Exec(ctx, `INSERT INTO partner_commissions(partner_id, sale_id, rate_percent, amount_cents, period, status, paid_at, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				*parID, saleID, rate, int(math.Round(float64(py.amount)*rate/100)), period, cst, paidAt, py.when); err != nil {
				return err
			}
		}
	}

	// ---------------------------------------------------------------- Conta do tutor de demonstração: assinatura ativa
	var demo string
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE email='tutor@demo.petgps.test'`).Scan(&demo); err == nil {
		var live bool
		_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1 AND status IN ('AUTHORIZED','PAUSED'))`, demo).Scan(&live)
		if !live {
			pl := plans["anual"]
			st := ago(64)
			var subID string
			if err := tx.QueryRow(ctx, `WITH n AS (SELECT gen_random_uuid() AS id)
				INSERT INTO subscriptions(id, user_id, plan_id, status, external_reference, mp_preapproval_id, amount_cents, billing_frequency, billing_frequency_type,
				  commitment_months, setup_fee_cents, setup_fee_paid_at, started_at, commitment_ends_at, next_billing_at, created_at)
				SELECT n.id, $1, $2, 'AUTHORIZED', 'sub:'||n.id, 'showcase-demo', $3, 1, 'months', 12, 5000, $4, $4, $5, $6, $4 FROM n RETURNING id`,
				demo, pl.id, pl.amount, st, st.AddDate(0, 12, 0), st.AddDate(0, 3, 0)).Scan(&subID); err != nil {
				return err
			}
			for i, t := range []time.Time{st, st, st.AddDate(0, 1, 0), st.AddDate(0, 2, 0)} {
				kind, amt := "SUBSCRIPTION", pl.amount
				if i == 0 {
					kind, amt = "SETUP_FEE", 5000
				}
				if _, err := tx.Exec(ctx, `INSERT INTO payments(user_id, subscription_id, kind, provider_payment_id, status, status_detail, amount_cents, paid_at, created_at)
					VALUES ($1,$2,$3,$4,'APPROVED','accredited',$5,$6,$6)`, demo, subID, kind, fmt.Sprintf("showcase-demo-%d", i), amt, t); err != nil {
					return err
				}
			}
		}
		// Thor da conta de demonstração: algumas leituras com localização
		rows, err := tx.Query(ctx, `SELECT p.id, p.name, t.id FROM pets p JOIN nfc_tags t ON t.pet_id=p.id AND t.status='ACTIVE' WHERE p.owner_id=$1`, demo)
		if err != nil {
			return err
		}
		for rows.Next() {
			var pt pet
			if err := rows.Scan(&pt.id, &pt.name, &pt.tagID); err != nil {
				rows.Close()
				return err
			}
			pt.owner, pt.lat, pt.lng, pt.activated, pt.status = demo, -23.5613, -46.6565, ago(60), "ACTIVE"
			pets = append(pets, pt)
		}
		rows.Close()
	}

	// ---------------------------------------------------------------- Animais perdidos/encontrados
	lostIdx := map[int]bool{}
	for len(lostIdx) < 4 {
		i := r.Intn(len(pets))
		if pets[i].tagID != "" {
			lostIdx[i] = true
		}
	}
	n := 0
	for i := range lostIdx {
		st := "LOST"
		if n >= 3 {
			st = "FOUND"
		}
		pets[i].status = st
		if _, err := tx.Exec(ctx, `UPDATE pets SET status=$2, lost_since=CASE WHEN $2='LOST' THEN $3::timestamptz END WHERE id=$1`, pets[i].id, st, ago(1+float64(r.Intn(4)))); err != nil {
			return err
		}
		n++
	}

	// ---------------------------------------------------------------- Leituras e localizações
	sources := []string{"NFC", "NFC", "QR", "QR", "NFC", "LINK"}
	scanCount, locCount := 0, 0
	for i, pt := range pets {
		if pt.tagID == "" {
			continue
		}
		k := r.Intn(4)
		if pt.status == "LOST" {
			k = 5 + r.Intn(5)
		}
		if lostIdx[i] && pt.status == "FOUND" {
			k = 3
		}
		for j := 0; j < k; j++ {
			span := now.Sub(pt.activated).Hours() / 24
			when := ago(span * math.Pow(r.Float64(), 1.3))
			if pt.status == "LOST" && j > 1 {
				when = ago(r.Float64() * 3)
			}
			if when.Before(pt.activated) {
				when = pt.activated.Add(2 * time.Hour)
			}
			x := r.Float64()
			locStatus := "GRANTED"
			switch {
			case x < 0.14:
				locStatus = "DENIED"
			case x < 0.20:
				locStatus = "TIMEOUT"
			case x < 0.25:
				locStatus = "PENDING"
			}
			suspicious := r.Float64() < 0.02
			var scanID string
			if err := tx.QueryRow(ctx, `INSERT INTO scan_events(tag_id, pet_id, owner_id, source, location_status, ip_hash, user_agent, suspicious, created_at)
				VALUES ($1,$2,$3,$4,$5,$6,'Mozilla/5.0 (Linux; Android 14) Mobile',$7,$8) RETURNING id`,
				pt.tagID, pt.id, pt.owner, pick(sources), locStatus, fmt.Sprintf("showcase%x", r.Int63()), suspicious, when).Scan(&scanID); err != nil {
				return err
			}
			scanCount++
			if locStatus != "GRANTED" {
				if locStatus == "DENIED" {
					if _, err := tx.Exec(ctx, `INSERT INTO consent_records(subject_type, scan_event_id, purpose, granted, policy_version, created_at) VALUES ('VISITOR',$1,'LOCATION_SHARE',false,'2026-12-01',$2)`, scanID, when); err != nil {
						return err
					}
				}
				continue
			}
			acc := []float64{6, 9, 12, 15, 22, 35, 48, 80, 140, 320, 900}[r.Intn(11)]
			spread := 0.045
			if pt.status == "LOST" {
				spread = 0.012
			}
			lat := pt.lat + (r.Float64()*2-1)*spread
			lng := pt.lng + (r.Float64()*2-1)*spread
			if _, err := tx.Exec(ctx, `INSERT INTO consent_records(subject_type, scan_event_id, purpose, granted, policy_version, created_at) VALUES ('VISITOR',$1,'LOCATION_SHARE',true,'2026-12-01',$2)`, scanID, when); err != nil {
				return err
			}
			var locID string
			if err := tx.QueryRow(ctx, `INSERT INTO location_events(scan_event_id, tag_id, pet_id, owner_id, latitude, longitude, accuracy_m, method, precision_level, captured_at, created_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,'GPS',$8,$9,$9) RETURNING id`,
				scanID, pt.tagID, pt.id, pt.owner, math.Round(lat*1e6)/1e6, math.Round(lng*1e6)/1e6, acc, PrecisionLevel("GPS", &acc), when).Scan(&locID); err != nil {
				return err
			}
			locCount++
			nst, lastErr := "SENT", (*string)(nil)
			if r.Float64() < 0.03 {
				nst, lastErr = "FAILED", ptr("smtp: 451 temporary failure")
			}
			if _, err := tx.Exec(ctx, `INSERT INTO notification_logs(user_id, channel, template, recipient, payload, dedupe_key, status, attempts, last_error, sent_at, created_at, updated_at)
				SELECT $1,'EMAIL','location_shared',u.email,'{}',$2,$3,1,$4,CASE WHEN $3='SENT' THEN $5::timestamptz END,$5,$5 FROM users u WHERE u.id=$1`,
				pt.owner, "showcase:loc:"+locID, nst, lastErr, when); err != nil {
				return err
			}
		}
	}

	// ---------------------------------------------------------------- Trilha de auditoria (amostra)
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(actor_user_id, actor_role, action, entity_type, entity_id, metadata, created_at)
		SELECT u.id, 'SUPER_ADMIN', a.action, a.et, NULL, '{}', now() - (a.h || ' hours')::interval
		FROM users u, (VALUES ('tags.batch_created','batch',20*24),('tags.assigned','partner',19*24),('admin.partner_created','partner',30*24),('plan.updated','plan',12*24),('admin.export','export',3)) a(action, et, h)
		WHERE u.email='admin@demo.petgps.test'`); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("Vitrine criada: %d parceiros, %d tutores, %d animais, %d leituras, %d localizações.\n", len(partners), customers, len(pets), scanCount, locCount)
	fmt.Println("Senha de todas as contas: " + DemoPassword + " (ex.: equipe1@showcase.petgps.test — parceiro de São Paulo)")
	return nil
}

func ptr[T any](v T) *T { return &v }
func ptrTime(t time.Time) *time.Time { return &t }

func asciiFold(s string) string {
	r := strings.NewReplacer("á", "a", "à", "a", "ã", "a", "â", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ç", "c", "Á", "A", "É", "E", "Í", "I", "Ó", "O", "Ú", "U")
	return r.Replace(s)
}

// feminize ajusta os textos de exemplo para animais fêmeas.
func feminize(s string) string {
	return strings.NewReplacer("Alérgico", "Alérgica", "Cardíaco", "Cardíaca", "assustado", "assustada",
		"brincalhão", "brincalhona", "Desconfiado", "Desconfiada", "perdido", "perdida").Replace(s)
}
