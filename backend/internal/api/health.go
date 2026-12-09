package api

import (
	"context"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"

	"petgps/internal/notify"
)

// Carteira de saúde: disponível para todos os tutores (com ou sem assinatura).

var healthKinds = []string{"VACCINE", "DEWORMER", "ANTIPARASITIC", "EXAM", "VISIT", "OTHER"}

var healthKindLabel = map[string]string{
	"VACCINE": "a vacina", "DEWORMER": "o vermífugo", "ANTIPARASITIC": "o antipulgas/carrapatos",
	"EXAM": "o exame", "VISIT": "a consulta", "OTHER": "o cuidado",
}

// healthReminderDays: antecedência do primeiro lembrete; o segundo sai no dia.
const healthReminderDays = 7

type healthProfileIn struct {
	Neutered    *bool    `json:"neutered"`
	NeuteredOn  *string  `json:"neutered_on"`
	Microchip   string   `json:"microchip"`
	Allergies   string   `json:"allergies"`
	Conditions  string   `json:"conditions"`
	Medications string   `json:"medications"`
	WeightKg    *float64 `json:"weight_kg"`
	VetName     string   `json:"vet_name"`
	VetPhone    *string  `json:"vet_phone"`
}

func (in *healthProfileIn) validate() error {
	v := newV()
	v.date("neutered_on", &in.NeuteredOn)
	if in.Neutered == nil || !*in.Neutered {
		in.NeuteredOn = nil
	}
	v.str("microchip", &in.Microchip, 0, 40)
	v.str("allergies", &in.Allergies, 0, 1000)
	v.str("conditions", &in.Conditions, 0, 1000)
	v.str("medications", &in.Medications, 0, 1000)
	v.str("vet_name", &in.VetName, 0, 120)
	v.phone("vet_phone", &in.VetPhone)
	if in.WeightKg != nil && (*in.WeightKg <= 0 || *in.WeightKg >= 200) {
		v.add("weight_kg", "peso inválido")
	}
	return v.err()
}

type healthRecordIn struct {
	Kind      string  `json:"kind"`
	Name      string  `json:"name"`
	AppliedOn *string `json:"applied_on"`
	NextDueOn *string `json:"next_due_on"`
	VetName   string  `json:"vet_name"`
	Notes     string  `json:"notes"`
}

func (in *healthRecordIn) validate() error {
	v := newV()
	v.oneOf("kind", in.Kind, healthKinds...)
	v.str("name", &in.Name, 1, 120)
	v.str("vet_name", &in.VetName, 0, 120)
	v.str("notes", &in.Notes, 0, 1000)
	applied := v.date("applied_on", &in.AppliedOn)
	if in.AppliedOn == nil && v.fields["applied_on"] == "" {
		v.add("applied_on", "obrigatório")
	}
	if in.NextDueOn != nil && *in.NextDueOn == "" {
		in.NextDueOn = nil
	}
	if in.NextDueOn != nil {
		next, err := time.Parse("2006-01-02", *in.NextDueOn)
		switch {
		case err != nil || next.Year() > time.Now().Year()+10:
			v.add("next_due_on", "data inválida")
		case applied != nil && next.Before(*applied):
			v.add("next_due_on", "deve ser depois da aplicação")
		}
	}
	return v.err()
}

const healthRecordCols = `id, kind, name, applied_on::text AS applied_on, next_due_on::text AS next_due_on, vet_name, notes, created_at, updated_at`

func (s *Server) getPetHealth(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.ownedPet(ctx, id, mustPrincipal(c).UserID); err != nil {
		return err
	}
	prof, err := s.queryList(ctx, `SELECT neutered, neutered_on::text AS neutered_on, microchip, allergies, conditions, medications,
		weight_kg::float8 AS weight_kg, vet_name, vet_phone, updated_at FROM pet_health WHERE pet_id=$1`, id)
	if err != nil {
		return err
	}
	var profile any = fiber.Map{"neutered": nil, "neutered_on": nil, "microchip": "", "allergies": "", "conditions": "", "medications": "",
		"weight_kg": nil, "vet_name": "", "vet_phone": nil, "updated_at": nil}
	if len(prof) > 0 {
		profile = prof[0]
	}
	records, err := s.queryList(ctx, `SELECT `+healthRecordCols+` FROM pet_health_records WHERE pet_id=$1 ORDER BY applied_on DESC, created_at DESC`, id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"profile": profile, "records": records})
}

func (s *Server) putPetHealth(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var in healthProfileIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.ownedPet(ctx, id, mustPrincipal(c).UserID); err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO pet_health(pet_id, neutered, neutered_on, microchip, allergies, conditions, medications, weight_kg, vet_name, vet_phone)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (pet_id) DO UPDATE SET neutered=$2, neutered_on=$3, microchip=$4, allergies=$5, conditions=$6, medications=$7,
		  weight_kg=$8, vet_name=$9, vet_phone=$10, updated_at=now()`,
		id, in.Neutered, in.NeuteredOn, in.Microchip, in.Allergies, in.Conditions, in.Medications, in.WeightKg, in.VetName, in.VetPhone); err != nil {
		return err
	}
	return s.getPetHealth(c)
}

func (s *Server) createHealthRecord(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var in healthRecordIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.ownedPet(ctx, id, mustPrincipal(c).UserID); err != nil {
		return err
	}
	var count int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM pet_health_records WHERE pet_id=$1`, id).Scan(&count); err != nil {
		return err
	}
	if count >= 500 {
		return apiErr(422, "limit", "limite de registros de saúde atingido")
	}
	rows, err := s.queryList(ctx, `INSERT INTO pet_health_records(pet_id, kind, name, applied_on, next_due_on, vet_name, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING `+healthRecordCols, id, in.Kind, in.Name, in.AppliedOn, in.NextDueOn, in.VetName, in.Notes)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(rows[0])
}

func (s *Server) updateHealthRecord(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	rid, err := paramUUID(c, "rid")
	if err != nil {
		return err
	}
	var in healthRecordIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.ownedPet(ctx, id, mustPrincipal(c).UserID); err != nil {
		return err
	}
	rows, err := s.queryList(ctx, `UPDATE pet_health_records SET kind=$3, name=$4, applied_on=$5, next_due_on=$6, vet_name=$7, notes=$8, updated_at=now()
		WHERE id=$1 AND pet_id=$2 RETURNING `+healthRecordCols, rid, id, in.Kind, in.Name, in.AppliedOn, in.NextDueOn, in.VetName, in.Notes)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errNotFound
	}
	return c.JSON(rows[0])
}

func (s *Server) deleteHealthRecord(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	rid, err := paramUUID(c, "rid")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.ownedPet(ctx, id, mustPrincipal(c).UserID); err != nil {
		return err
	}
	tag, err := s.DB.Exec(ctx, `DELETE FROM pet_health_records WHERE id=$1 AND pet_id=$2`, rid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return c.SendStatus(204)
}

// healthUpcoming lista, de todos os animais do tutor, as próximas doses (atrasadas ou nos próximos 30 dias).
// Só vale o registro mais recente de cada cuidado: registrar a nova dose "baixa" a anterior.
func (s *Server) healthUpcoming(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT r.id, r.pet_id, p.name AS pet_name, r.kind, r.name, r.next_due_on::text AS next_due_on,
		(r.next_due_on - current_date) AS days_left
		FROM pet_health_records r JOIN pets p ON p.id=r.pet_id
		WHERE p.owner_id=$1 AND p.deleted_at IS NULL AND r.next_due_on IS NOT NULL
		  AND r.next_due_on <= current_date + 30
		  AND NOT EXISTS (SELECT 1 FROM pet_health_records n WHERE n.pet_id=r.pet_id AND n.kind=r.kind
		                  AND lower(n.name)=lower(r.name) AND n.applied_on > r.applied_on)
		ORDER BY r.next_due_on LIMIT 20`, mustPrincipal(c).UserID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

// RunHealthReminders enfileira os lembretes de doses: 7 dias antes e no dia (e-mail sempre; push se ativado).
// A dedupe_key inclui a data da dose e a etapa, então cada lembrete sai uma vez só.
func (s *Server) RunHealthReminders(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `SELECT r.id, r.kind, r.name, r.applied_on, r.next_due_on, (r.next_due_on - current_date), p.id, p.name, p.sex, u.id, u.email
		FROM pet_health_records r JOIN pets p ON p.id=r.pet_id JOIN users u ON u.id=p.owner_id
		WHERE r.next_due_on BETWEEN current_date AND current_date + $1::int
		  AND p.deleted_at IS NULL AND u.deleted_at IS NULL AND u.status='ACTIVE'
		  AND NOT EXISTS (SELECT 1 FROM pet_health_records n WHERE n.pet_id=r.pet_id AND n.kind=r.kind
		                  AND lower(n.name)=lower(r.name) AND n.applied_on > r.applied_on)`, healthReminderDays)
	if err != nil {
		return err
	}
	type due struct {
		id, kind, name, petID, petName, petSex, userID, email string
		applied, next                                         time.Time
		days                                                  int
	}
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.kind, &d.name, &d.applied, &d.next, &d.days, &d.petID, &d.petName, &d.petSex, &d.userID, &d.email); err != nil {
			rows.Close()
			return err
		}
		list = append(list, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range list {
		days := d.days
		stage, dueText := "soon", "vence em "+strconv.Itoa(days)+" dias"
		switch {
		case days <= 0:
			stage, dueText = "today", "vence hoje"
		case days == 1:
			dueText = "vence amanhã"
		}
		payload := map[string]any{
			"pet_name": d.petName, "pet_sex": d.petSex, "record_name": d.name, "record_kind": healthKindLabel[d.kind],
			"due_text": dueText, "due_date": d.next.Format("02/01/2006"), "applied_date": d.applied.Format("02/01/2006"),
			"panel_url": s.Cfg.PublicBaseURL + "/app/animais/" + d.petID + "?aba=saude",
		}
		base := "health:" + d.id + ":" + d.next.Format("2006-01-02") + ":" + stage
		if err := s.enqueueHealthReminder(ctx, d.userID, d.email, payload, base); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) enqueueHealthReminder(ctx context.Context, userID, email string, payload map[string]any, base string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &userID, Channel: notify.Email, Template: "health_reminder",
		Recipient: email, Payload: payload, DedupeKey: base + ":email"}); err != nil {
		return err
	}
	if err := s.enqueuePush(ctx, tx, userID, "health_reminder", payload, base, time.Time{}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
