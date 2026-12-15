package api

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	qrcode "github.com/skip2/go-qrcode"

	"petgps/internal/notify"
	"petgps/internal/security"
)

func (s *Server) tagURL(code, source string) string {
	u := s.Cfg.PublicBaseURL + "/p/" + security.FormatPublicCode(code)
	if source != "" {
		u += "?s=" + source
	}
	return u
}

var errTagUnavailable = apiErr(422, "tag_unavailable", "código inválido ou tag indisponível para ativação")

type tagRow struct {
	ID, Code, Status, PinEnc string
	PartnerID, OwnerID       *string
}

func (s *Server) lockTagByCode(ctx context.Context, tx pgx.Tx, code string) (*tagRow, error) {
	norm := security.NormalizePublicCode(code)
	if norm == "" {
		return nil, errTagUnavailable
	}
	var t tagRow
	err := tx.QueryRow(ctx, `SELECT id, public_code, status, activation_pin_enc, partner_id, owner_id FROM nfc_tags WHERE public_code=$1 FOR UPDATE`, norm).
		Scan(&t.ID, &t.Code, &t.Status, &t.PinEnc, &t.PartnerID, &t.OwnerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errTagUnavailable
	}
	return &t, err
}

func activatable(status string) bool {
	return status == "IN_STOCK" || status == "AVAILABLE" || status == "ACTIVATION_PENDING"
}

// activateTag vincula a tag ao animal/tutor. Chamador garante as permissões e a posse.
func (s *Server) activateTag(ctx context.Context, tx pgx.Tx, t *tagRow, petID, ownerID, actorID string, actorPartner *string) error {
	if _, err := tx.Exec(ctx, `UPDATE nfc_tags SET status='ACTIVE', pet_id=$2, owner_id=$3, activated_at=now(), updated_at=now() WHERE id=$1`,
		t.ID, petID, ownerID); err != nil {
		return err
	}
	trialEnds, err := startFirstTagTrial(ctx, tx, ownerID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tag_activations(tag_id, pet_id, owner_id, actor_id, partner_id, action) VALUES ($1,$2,$3,$4,$5,'ACTIVATED')`,
		t.ID, petID, ownerID, actorID, coalesce(actorPartner, t.PartnerID)); err != nil {
		return err
	}
	// origem comercial: tag do estoque de um parceiro atribui o cliente a esse parceiro (se ainda não houver)
	if t.PartnerID != nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET origin_partner_id=$2 WHERE id=$1 AND origin_partner_id IS NULL`, ownerID, *t.PartnerID); err != nil {
			return err
		}
	}
	var email, petName string
	if err := tx.QueryRow(ctx, `SELECT u.email, p.name FROM users u, pets p WHERE u.id=$1 AND p.id=$2`, ownerID, petID).Scan(&email, &petName); err != nil {
		return err
	}
	payload := map[string]any{"pet_name": petName, "tag_code": security.FormatPublicCode(t.Code), "when": fmtWhen(s.Now()),
		"panel_url": s.Cfg.PublicBaseURL + "/app/tags"}
	if trialEnds != nil {
		payload["trial_until"] = trialEnds.In(brTZ).Format("02/01/2006")
	}
	_, err = notify.Enqueue(ctx, tx, notify.Notification{UserID: &ownerID, Channel: notify.Email, Template: "tag_activated", Recipient: email,
		Payload:   payload,
		DedupeKey: "tag_activated:" + t.ID + ":" + petID})
	return err
}

func coalesce(a, b *string) *string {
	if a != nil {
		return a
	}
	return b
}

// ---------------------------------------------------------------- Tutor

func (s *Server) listMyTags(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT t.id, t.public_code, t.status, t.activated_at, t.pet_id, p.name AS pet_name, p.photo_key AS pet_photo_key,
		(SELECT max(created_at) FROM scan_events se WHERE se.tag_id=t.id) AS last_scan_at,
		(SELECT count(*) FROM scan_events se WHERE se.tag_id=t.id) AS scans
		FROM nfc_tags t LEFT JOIN pets p ON p.id=t.pet_id WHERE t.owner_id=$1 ORDER BY t.activated_at DESC NULLS LAST`, mustPrincipal(c).UserID)
	if err != nil {
		return err
	}
	for _, it := range items {
		code, _ := it["public_code"].(string)
		it["display_code"] = security.FormatPublicCode(code)
		it["public_url"] = s.tagURL(code, "")
	}
	s.attachPhotos(items, "pet_photo_key", "pet_photo_url")
	return c.JSON(fiber.Map{"items": items})
}

// checkTagForActivation informa ao tutor logado a situação de um código, SEM registrar leitura.
// Estados: available (pode ativar), mine_active / mine_blocked (já é sua),
// taken (ativa por outra pessoa), unavailable (inexistente, bloqueada ou desativada — resposta única
// para não permitir enumeração).
func (s *Server) checkTagForActivation(c *fiber.Ctx) error {
	norm := security.NormalizePublicCode(c.Query("code"))
	if norm == "" {
		return c.JSON(fiber.Map{"state": "invalid"})
	}
	p := mustPrincipal(c)
	var id, status string
	var owner, petName *string
	err := s.DB.QueryRow(c.UserContext(), `SELECT t.id, t.status, t.owner_id, p.name FROM nfc_tags t LEFT JOIN pets p ON p.id=t.pet_id WHERE t.public_code=$1`, norm).
		Scan(&id, &status, &owner, &petName)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(fiber.Map{"state": "unavailable", "display_code": security.FormatPublicCode(norm)})
	}
	if err != nil {
		return err
	}
	out := fiber.Map{"display_code": security.FormatPublicCode(norm)}
	mine := owner != nil && *owner == p.UserID
	switch {
	case activatable(status):
		out["state"] = "available"
	case mine && status == "ACTIVE":
		out["state"], out["tag_id"], out["pet_name"] = "mine_active", id, petName
	case mine && status == "BLOCKED":
		out["state"], out["tag_id"], out["pet_name"] = "mine_blocked", id, petName
	case status == "ACTIVE":
		out["state"] = "taken"
	default:
		out["state"] = "unavailable"
	}
	return c.JSON(out)
}

// staffCheckTag diz a quem vende (admin ou parceiro) se a tag lida pode ser ativada na venda, SEM registrar leitura.
// Estados: available; partner_stock (só para o admin: está no estoque de um parceiro); not_in_stock (só para o
// parceiro: não é do estoque dele, sem dizer de quem é); unavailable (inexistente, já ativa, bloqueada ou desativada).
func (s *Server) staffCheckTag(partner bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		norm := security.NormalizePublicCode(c.Query("code"))
		if norm == "" {
			return c.JSON(fiber.Map{"state": "unavailable"})
		}
		out := fiber.Map{"display_code": security.FormatPublicCode(norm), "state": "unavailable"}
		var status string
		var partnerID, partnerName *string
		err := s.DB.QueryRow(c.UserContext(), `SELECT t.status, t.partner_id, pa.name FROM nfc_tags t
			LEFT JOIN partners pa ON pa.id=t.partner_id WHERE t.public_code=$1`, norm).Scan(&status, &partnerID, &partnerName)
		if errors.Is(err, pgx.ErrNoRows) {
			if partner {
				out["state"] = "not_in_stock"
			}
			return c.JSON(out)
		}
		if err != nil {
			return err
		}
		switch {
		case partner && (partnerID == nil || *partnerID != pid(c)):
			out["state"] = "not_in_stock"
		case !activatable(status):
			// mantém unavailable
		case !partner && partnerID != nil:
			out["state"], out["partner_name"] = "partner_stock", partnerName
		default:
			out["state"] = "available"
		}
		return c.JSON(out)
	}
}

type activateReq struct {
	Code  string `json:"code"`
	PIN   string `json:"pin"` // ignorado: aceito só para versões antigas do site em cache
	PetID string `json:"pet_id"`
}

func (s *Server) activateMyTag(c *fiber.Ctx) error {
	var r activateReq
	if err := bind(c, &r); err != nil {
		return err
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	if !uuidRe.MatchString(r.PetID) || s.ownedPet(ctx, r.PetID, p.UserID) != nil {
		return &APIError{Status: 422, Code: "validation", Message: "selecione um animal válido", Fields: map[string]string{"pet_id": "inválido"}}
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	t, err := s.lockTagByCode(ctx, tx, r.Code)
	if err != nil {
		return err
	}
	if !activatable(t.Status) {
		tx.Rollback(ctx)
		s.audit(c, nil, "tag.activation_failed", "tag", t.ID, map[string]any{"status": t.Status})
		return errTagUnavailable
	}
	if err := s.activateTag(ctx, tx, t, r.PetID, p.UserID, p.UserID, nil); err != nil {
		return err
	}
	s.audit(c, tx, "tag.activated", "tag", t.ID, map[string]any{"pet_id": r.PetID})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": t.ID, "display_code": security.FormatPublicCode(t.Code), "public_url": s.tagURL(t.Code, "")})
}

func (s *Server) setMyTagStatus(c *fiber.Ctx, from, to, action string) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var code string
	var petID *string
	err = tx.QueryRow(ctx, `UPDATE nfc_tags SET status=$4, updated_at=now() WHERE id=$1 AND owner_id=$2 AND status=$3 RETURNING public_code, pet_id`,
		id, p.UserID, from, to).Scan(&code, &petID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apiErr(409, "invalid_state", "a tag não está em um estado que permita esta ação")
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tag_activations(tag_id, pet_id, owner_id, actor_id, action) VALUES ($1,$2,$3,$3,$4)`, id, petID, p.UserID, action); err != nil {
		return err
	}
	if to == "BLOCKED" {
		var petName string
		if petID != nil {
			_ = tx.QueryRow(ctx, `SELECT name FROM pets WHERE id=$1`, *petID).Scan(&petName)
		}
		if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &p.UserID, Channel: notify.Email, Template: "tag_blocked", Recipient: p.Email,
			Payload:   map[string]any{"tag_code": security.FormatPublicCode(code), "pet_name": petName, "when": fmtWhen(s.Now()), "panel_url": s.Cfg.PublicBaseURL + "/app/tags"},
			DedupeKey: "tag_blocked:" + id + ":" + s.Now().Format(time.RFC3339Nano)}); err != nil {
			return err
		}
	}
	s.audit(c, tx, "tag."+strings.ToLower(action), "tag", id, nil)
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"id": id, "status": to})
}

func (s *Server) blockMyTag(c *fiber.Ctx) error   { return s.setMyTagStatus(c, "ACTIVE", "BLOCKED", "BLOCKED") }
func (s *Server) unblockMyTag(c *fiber.Ctx) error { return s.setMyTagStatus(c, "BLOCKED", "ACTIVE", "UNBLOCKED") }

// replaceMyTag ativa uma tag nova para o mesmo animal e marca a antiga como REPLACED.
func (s *Server) replaceMyTag(c *fiber.Ctx) error {
	oldID, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var r struct {
		Code string `json:"code"`
		PIN  string `json:"pin"` // ignorado: aceito só para versões antigas do site em cache
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var petID *string
	err = tx.QueryRow(ctx, `SELECT pet_id FROM nfc_tags WHERE id=$1 AND owner_id=$2 AND status IN ('ACTIVE','BLOCKED','LOST') FOR UPDATE`, oldID, p.UserID).Scan(&petID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && petID == nil) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	t, err := s.lockTagByCode(ctx, tx, r.Code)
	if err != nil {
		return err
	}
	if t.ID == oldID || !activatable(t.Status) {
		return errTagUnavailable
	}
	if err := s.activateTag(ctx, tx, t, *petID, p.UserID, p.UserID, nil); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE nfc_tags SET status='REPLACED', replaced_by_tag_id=$2, updated_at=now() WHERE id=$1`, oldID, t.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tag_activations(tag_id, pet_id, owner_id, actor_id, action, reason) VALUES ($1,$2,$3,$3,'REPLACED',$4)`,
		oldID, petID, p.UserID, "substituída por "+security.FormatPublicCode(t.Code)); err != nil {
		return err
	}
	s.audit(c, tx, "tag.replaced", "tag", oldID, map[string]any{"new_tag": t.ID})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"id": t.ID, "display_code": security.FormatPublicCode(t.Code), "replaced": oldID})
}

// ---------------------------------------------------------------- Administração de estoque

type newTag struct {
	ID, Code, PIN string
	Serial        int64
}

// createTags gera n tags com códigos aleatórios únicos (re-tenta colisões).
func (s *Server) createTags(ctx context.Context, tx pgx.Tx, n int, batchID string, partnerID *string, manufactured *string, given []string, givenPins []string) ([]newTag, error) {
	status := "IN_STOCK"
	if partnerID != nil {
		status = "AVAILABLE"
	}
	out := make([]newTag, 0, n)
	for i := 0; i < n; i++ {
		var code, pin string
		if given != nil {
			code = given[i]
			pin = givenPins[i]
		}
		if pin == "" {
			pin = security.NewPIN()
		}
		for attempt := 0; ; attempt++ {
			if given == nil {
				code = security.NewPublicCode()
			}
			enc, err := s.Signer.SealPIN(pin)
			if err != nil {
				return nil, err
			}
			var t newTag
			err = tx.QueryRow(ctx, `INSERT INTO nfc_tags(public_code, activation_pin_enc, batch_id, status, partner_id, manufactured_at)
				VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (public_code) DO NOTHING RETURNING id, serial`,
				code, enc, batchID, status, partnerID, manufactured).Scan(&t.ID, &t.Serial)
			if errors.Is(err, pgx.ErrNoRows) {
				if given != nil {
					return nil, &APIError{Status: 409, Code: "duplicate_code", Message: "código já existente: " + code}
				}
				if attempt > 5 {
					return nil, errors.New("não foi possível gerar código único")
				}
				continue
			}
			if err != nil {
				return nil, err
			}
			t.Code, t.PIN = code, pin
			out = append(out, t)
			break
		}
	}
	return out, nil
}

func (s *Server) checkPartner(ctx context.Context, id *string) error {
	if id == nil {
		return nil
	}
	var ok bool
	if !uuidRe.MatchString(*id) || s.DB.QueryRow(ctx, `SELECT true FROM partners WHERE id=$1 AND deleted_at IS NULL`, *id).Scan(&ok) != nil {
		return &APIError{Status: 422, Code: "validation", Message: "parceiro inválido", Fields: map[string]string{"partner_id": "inválido"}}
	}
	return nil
}

func (s *Server) adminCreateBatch(c *fiber.Ctx) error {
	var r struct {
		Label          string  `json:"label"`
		Quantity       int     `json:"quantity"`
		PartnerID      *string `json:"partner_id"`
		ManufacturedAt *string `json:"manufactured_at"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	v := newV()
	v.str("label", &r.Label, 1, 120)
	if r.Quantity < 1 || r.Quantity > 5000 {
		v.add("quantity", "entre 1 e 5000")
	}
	v.date("manufactured_at", &r.ManufacturedAt)
	if err := v.err(); err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.checkPartner(ctx, r.PartnerID); err != nil {
		return err
	}
	p := mustPrincipal(c)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var batchID string
	if err := tx.QueryRow(ctx, `INSERT INTO tag_batches(label, quantity, partner_id, created_by) VALUES ($1,$2,$3,$4) RETURNING id`,
		r.Label, r.Quantity, r.PartnerID, p.UserID).Scan(&batchID); err != nil {
		return err
	}
	tags, err := s.createTags(ctx, tx, r.Quantity, batchID, r.PartnerID, r.ManufacturedAt, nil, nil)
	if err != nil {
		return err
	}
	s.audit(c, tx, "tags.batch_created", "batch", batchID, map[string]any{"quantity": r.Quantity, "partner_id": r.PartnerID})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"batch_id": batchID, "created": len(tags)})
}

// adminImportTags importa CSV (cabeçalho: public_code[,pin][,manufactured_at]) de tags já gravadas pelo fornecedor.
func (s *Server) adminImportTags(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return apiErr(400, "missing_file", "envie o CSV no campo 'file'")
	}
	if fh.Size > 2*1024*1024 {
		return apiErr(413, "too_large", "CSV máximo de 2 MB")
	}
	label := strings.TrimSpace(c.FormValue("label"))
	if label == "" {
		label = "Importação " + s.Now().Format("2006-01-02 15:04")
	}
	var partnerID *string
	if pid := c.FormValue("partner_id"); pid != "" {
		partnerID = &pid
	}
	ctx := c.UserContext()
	if err := s.checkPartner(ctx, partnerID); err != nil {
		return err
	}
	f, err := fh.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	rd := csv.NewReader(io.LimitReader(f, 2*1024*1024))
	rd.TrimLeadingSpace = true
	header, err := rd.Read()
	if err != nil {
		return apiErr(422, "invalid_csv", "CSV vazio ou inválido")
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\uFEFF")))] = i
	}
	ci, ok := col["public_code"]
	if !ok {
		return apiErr(422, "invalid_csv", "coluna obrigatória: public_code")
	}
	var codes, pins []string
	seen := map[string]bool{}
	line := 1
	for {
		rec, err := rd.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			return apiErr(422, "invalid_csv", fmt.Sprintf("linha %d: %v", line, err))
		}
		code := security.NormalizePublicCode(rec[ci])
		if code == "" {
			return apiErr(422, "invalid_csv", fmt.Sprintf("linha %d: código inválido (10 caracteres [0-9a-z])", line))
		}
		if seen[code] {
			return apiErr(422, "invalid_csv", fmt.Sprintf("linha %d: código repetido", line))
		}
		seen[code] = true
		pin := ""
		if pi, ok := col["pin"]; ok && pi < len(rec) {
			pin = strings.TrimSpace(rec[pi])
			if pin != "" && (len(pin) < 4 || len(pin) > 8 || strings.Trim(pin, "0123456789") != "") {
				return apiErr(422, "invalid_csv", fmt.Sprintf("linha %d: PIN deve ter 4 a 8 dígitos", line))
			}
		}
		codes, pins = append(codes, code), append(pins, pin)
		if len(codes) > 5000 {
			return apiErr(422, "invalid_csv", "máximo de 5000 linhas por importação")
		}
	}
	if len(codes) == 0 {
		return apiErr(422, "invalid_csv", "nenhuma linha de dados")
	}
	p := mustPrincipal(c)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var batchID string
	if err := tx.QueryRow(ctx, `INSERT INTO tag_batches(label, quantity, partner_id, created_by) VALUES ($1,$2,$3,$4) RETURNING id`,
		label, len(codes), partnerID, p.UserID).Scan(&batchID); err != nil {
		return err
	}
	if _, err := s.createTags(ctx, tx, len(codes), batchID, partnerID, nil, codes, pins); err != nil {
		return err
	}
	s.audit(c, tx, "tags.imported", "batch", batchID, map[string]any{"quantity": len(codes)})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"batch_id": batchID, "created": len(codes)})
}

func (s *Server) adminAssignTags(c *fiber.Ctx) error {
	var r struct {
		TagIDs    []string `json:"tag_ids"`
		BatchID   *string  `json:"batch_id"`
		PartnerID *string  `json:"partner_id"` // null = devolve ao estoque central
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.checkPartner(ctx, r.PartnerID); err != nil {
		return err
	}
	for _, id := range r.TagIDs {
		if !uuidRe.MatchString(id) {
			return apiErr(422, "validation", "tag_ids inválido")
		}
	}
	if r.BatchID != nil && !uuidRe.MatchString(*r.BatchID) {
		return apiErr(422, "validation", "batch_id inválido")
	}
	if len(r.TagIDs) == 0 && r.BatchID == nil {
		return apiErr(422, "validation", "informe tag_ids ou batch_id")
	}
	status := "IN_STOCK"
	if r.PartnerID != nil {
		status = "AVAILABLE"
	}
	// só tags ainda não ativadas mudam de mãos
	tag, err := s.DB.Exec(ctx, `UPDATE nfc_tags SET partner_id=$1, status=$2, updated_at=now()
		WHERE status IN ('IN_STOCK','AVAILABLE') AND (id = ANY($3::uuid[]) OR ($4::uuid IS NOT NULL AND batch_id=$4))`,
		r.PartnerID, status, r.TagIDs, r.BatchID)
	if err != nil {
		return err
	}
	s.audit(c, nil, "tags.assigned", "partner", fmt.Sprint(deref(r.PartnerID)), map[string]any{"count": tag.RowsAffected()})
	return c.JSON(fiber.Map{"updated": tag.RowsAffected()})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// adminSetTagStatus aplica transições administrativas permitidas.
func (s *Server) adminSetTagStatus(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var r struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	allowed := map[string][]string{
		"BLOCKED":            {"ACTIVE", "AVAILABLE", "IN_STOCK", "ACTIVATION_PENDING", "LOST"},
		"ACTIVE":             {"BLOCKED", "LOST"}, // desbloqueio (só se já tiver animal)
		"LOST":               {"ACTIVE", "AVAILABLE", "IN_STOCK"},
		"RETIRED":            {"IN_STOCK", "AVAILABLE", "BLOCKED", "LOST", "REPLACED", "ACTIVE"},
		"ACTIVATION_PENDING": {"IN_STOCK", "AVAILABLE"},
	}
	from, ok := allowed[r.Status]
	if !ok {
		return apiErr(422, "validation", "status inválido")
	}
	ctx := c.UserContext()
	var petID, ownerID *string
	err = s.DB.QueryRow(ctx, `UPDATE nfc_tags SET status=$2, updated_at=now() WHERE id=$1 AND status = ANY($3)
		AND ($2 <> 'ACTIVE' OR pet_id IS NOT NULL) RETURNING pet_id, owner_id`, id, r.Status, from).Scan(&petID, &ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apiErr(409, "invalid_state", "transição de status não permitida")
	}
	if err != nil {
		return err
	}
	action := map[string]string{"BLOCKED": "BLOCKED", "ACTIVE": "UNBLOCKED", "LOST": "REPORTED_LOST", "RETIRED": "RETIRED", "ACTIVATION_PENDING": "ASSIGNED"}[r.Status]
	p := mustPrincipal(c)
	if _, err := s.DB.Exec(ctx, `INSERT INTO tag_activations(tag_id, pet_id, owner_id, actor_id, action, reason) VALUES ($1,$2,$3,$4,$5,$6)`,
		id, petID, ownerID, p.UserID, action, truncateStr(r.Reason, 300)); err != nil {
		return err
	}
	s.audit(c, nil, "tag.admin_status", "tag", id, map[string]any{"status": r.Status, "reason": r.Reason})
	return c.JSON(fiber.Map{"id": id, "status": r.Status})
}

func truncateStr(s string, n int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > n {
		return string([]rune(s)[:n])
	}
	return s
}

func (s *Server) adminTags(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	where := []string{"true"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if st := c.Query("status"); st != "" {
		add("t.status=$%d", st)
	}
	if pid := c.Query("partner_id"); uuidRe.MatchString(pid) {
		add("t.partner_id=$%d", pid)
	}
	if bid := c.Query("batch_id"); uuidRe.MatchString(bid) {
		add("t.batch_id=$%d", bid)
	}
	if pg.Q != "" {
		norm := security.NormalizePublicCode(pg.Q)
		if norm != "" {
			add("t.public_code=$%d", norm)
		} else {
			add("(p.name ILIKE $%d OR u.email ILIKE $%[1]d)", likeQ(pg.Q))
		}
	}
	w := strings.Join(where, " AND ")
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM nfc_tags t LEFT JOIN pets p ON p.id=t.pet_id LEFT JOIN users u ON u.id=t.owner_id WHERE `+w, args...).Scan(&total); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT t.id, t.serial, t.public_code, t.status, t.manufactured_at, t.activated_at, t.created_at,
		t.pet_id, p.name AS pet_name, p.photo_key AS pet_photo_key, u.email AS owner_email, t.partner_id, pa.name AS partner_name, t.batch_id
		FROM nfc_tags t LEFT JOIN pets p ON p.id=t.pet_id LEFT JOIN users u ON u.id=t.owner_id LEFT JOIN partners pa ON pa.id=t.partner_id
		WHERE %s ORDER BY t.serial DESC LIMIT $%d OFFSET $%d`, w, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	for _, it := range items {
		code, _ := it["public_code"].(string)
		it["display_code"] = security.FormatPublicCode(code)
		it["public_url"] = s.tagURL(code, "")
	}
	s.attachPhotos(items, "pet_photo_key", "pet_photo_url")
	return listResponse(c, items, total, pg)
}

func (s *Server) adminTagQR(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var code string
	if err := s.DB.QueryRow(c.UserContext(), `SELECT public_code FROM nfc_tags WHERE id=$1`, id).Scan(&code); err != nil {
		return notFoundIf(err)
	}
	png, err := qrcode.Encode(s.tagURL(code, "qr"), qrcode.High, 512)
	if err != nil {
		return err
	}
	c.Set("Content-Type", "image/png")
	c.Set("Cache-Control", "private, max-age=3600")
	return c.Send(png)
}

func (s *Server) adminBatches(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT b.id, b.label, b.quantity, b.created_at, b.partner_id, pa.name AS partner_name,
		(SELECT count(*) FROM nfc_tags t WHERE t.batch_id=b.id AND t.status='ACTIVE') AS active,
		(SELECT count(*) FROM nfc_tags t WHERE t.batch_id=b.id AND t.status IN ('IN_STOCK','AVAILABLE')) AS in_stock
		FROM tag_batches b LEFT JOIN partners pa ON pa.id=b.partner_id ORDER BY b.created_at DESC LIMIT 200`)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

// adminBatchLabels exporta etiquetas (serial, código, URLs NFC/QR e PIN) para a gráfica/gravação NFC.
func (s *Server) adminBatchLabels(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	rows, err := s.DB.Query(ctx, `SELECT serial, public_code, activation_pin_enc, status FROM nfc_tags WHERE batch_id=$1 ORDER BY serial`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="etiquetas-`+id[:8]+`.csv"`)
	w := csv.NewWriter(c.Response().BodyWriter())
	_ = w.Write([]string{"serial", "codigo", "url_nfc", "url_qr", "pin_ativacao", "status"})
	n := 0
	for rows.Next() {
		var serial int64
		var code, enc, status string
		if err := rows.Scan(&serial, &code, &enc, &status); err != nil {
			return err
		}
		pin, err := s.Signer.OpenPIN(enc)
		if err != nil {
			pin = "ERRO"
		}
		_ = w.Write([]string{fmt.Sprintf("PG%07d", serial), security.FormatPublicCode(code), s.tagURL(code, "nfc"), s.tagURL(code, "qr"), pin, status})
		n++
	}
	w.Flush()
	s.audit(c, nil, "tags.labels_exported", "batch", id, map[string]any{"count": n})
	return rows.Err()
}
