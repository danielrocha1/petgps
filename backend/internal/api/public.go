package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"petgps/internal/notify"
	"petgps/internal/security"
)

// Regras de proteção da leitura pública.
const (
	scanReuseWindow      = 2 * time.Minute  // mesmo IP + mesma tag dentro da janela reutiliza o evento
	scanLocationWindow   = time.Hour        // prazo para enviar localização após abrir a página
	maxLocationsPerScan  = 5
	suspiciousScansHour  = 30               // leituras/hora da mesma tag que marcam como suspeito
	noLocationDelay      = 3 * time.Minute  // espera a localização antes de avisar "leitura sem localização"
	noLocationThrottle   = 30 * time.Minute // no máximo 1 aviso "sem localização" por tag nesse intervalo
)

var errTagNotAvailable = apiErr(404, "tag_unavailable", "identificação não disponível")

type publicPet struct {
	Name             string           `json:"name"`
	Species          string           `json:"species"`
	Breed            *string          `json:"breed"`
	Sex              string           `json:"sex"`
	AgeYears         *int             `json:"age_years"`
	Size             *string          `json:"size"`
	Color            *string          `json:"color"`
	PhotoURL         *string          `json:"photo_url"`
	Photos           []string         `json:"photos"` // galeria (fotos extras)
	Status           string           `json:"status"`
	LostSince        *time.Time       `json:"lost_since"`
	LostReport       string           `json:"lost_report,omitempty"`
	PhysicalTraits   string           `json:"physical_traits"`
	Behavior         string           `json:"behavior"`
	PublicMessage    string           `json:"public_message"`
	MedicalInfo      string           `json:"medical_info,omitempty"`
	MedicalCritical  bool             `json:"medical_critical"`
	HasWhatsApp      bool             `json:"has_whatsapp"`
	HasCall          bool             `json:"has_call"`
	EmergencyContact []map[string]any `json:"emergency_contacts"`
}

func scanSource(s string) string {
	switch strings.ToLower(s) {
	case "nfc":
		return "NFC"
	case "qr":
		return "QR"
	case "":
		return "UNKNOWN"
	}
	return "LINK"
}

func (s *Server) scanToken(scanID string) string { return s.Signer.Sign("scan", scanID) }

// publicTag abre o perfil público e registra a leitura.
func (s *Server) publicTag(c *fiber.Ctx) error {
	code := security.NormalizePublicCode(c.Params("code"))
	if code == "" {
		return errTagNotAvailable
	}
	ctx := c.UserContext()
	var tagID, status string
	var petID, ownerID *string
	err := s.DB.QueryRow(ctx, `SELECT id, status, pet_id, owner_id FROM nfc_tags WHERE public_code=$1`, code).Scan(&tagID, &status, &petID, &ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errTagNotAvailable
	}
	if err != nil {
		return err
	}
	if activatable(status) {
		// tag nova: leva o usuário à ativação (não há dado pessoal envolvido)
		return c.JSON(fiber.Map{"state": "not_activated", "code": security.FormatPublicCode(code)})
	}
	if status != "ACTIVE" || petID == nil || ownerID == nil {
		return errTagNotAvailable // bloqueada/perdida/substituída: nenhuma informação
	}

	var pet publicPet
	var birth *time.Time
	var photoKey *string
	var contactPhone *string
	var deleted *time.Time
	err = s.DB.QueryRow(ctx, `SELECT p.name, p.species, p.breed, p.sex, p.birth_date, p.size, p.color, p.photo_key, p.status, p.lost_since,
		CASE WHEN p.status='LOST' AND p.lost_report_public THEN p.lost_report ELSE '' END, p.deleted_at,
		pp.physical_traits, pp.behavior, pp.public_message, CASE WHEN pp.medical_info_public THEN pp.medical_info ELSE '' END,
		pp.medical_info_public AND pp.medical_critical, pp.contact_phone, pp.show_whatsapp, pp.show_call
		FROM pets p JOIN pet_profiles pp ON pp.pet_id=p.id WHERE p.id=$1`, *petID).
		Scan(&pet.Name, &pet.Species, &pet.Breed, &pet.Sex, &birth, &pet.Size, &pet.Color, &photoKey, &pet.Status, &pet.LostSince, &pet.LostReport, &deleted,
			&pet.PhysicalTraits, &pet.Behavior, &pet.PublicMessage, &pet.MedicalInfo, &pet.MedicalCritical, &contactPhone, &pet.HasWhatsApp, &pet.HasCall)
	if err != nil || deleted != nil || pet.Status == "INACTIVE" {
		return errTagNotAvailable
	}
	pet.HasWhatsApp = pet.HasWhatsApp && contactPhone != nil
	pet.HasCall = pet.HasCall && contactPhone != nil
	pet.PhotoURL = s.photoURL(photoKey)
	if birth != nil {
		y := int(s.Now().Sub(*birth).Hours() / 24 / 365.25)
		pet.AgeYears = &y
	}
	// Contatos de emergência na página pública fazem parte da assinatura.
	pet.EmergencyContact, err = s.queryList(ctx, `SELECT name, relationship, phone FROM emergency_contacts
		WHERE owner_id=$1 AND show_public AND (pet_id IS NULL OR pet_id=$2)
		  AND EXISTS (SELECT 1 FROM subscriptions WHERE user_id=$1
		      AND (status='AUTHORIZED' OR (status='PAUSED' AND credit_resume_at IS NOT NULL))) ORDER BY created_at LIMIT 3`, *ownerID, *petID)
	if err != nil {
		return err
	}
	gallery, err := s.petGallery(ctx, *petID)
	if err != nil {
		return err
	}
	pet.Photos = []string{}
	for _, g := range gallery {
		if u, ok := g["url"].(*string); ok && u != nil {
			pet.Photos = append(pet.Photos, *u)
		}
	}

	scanID, err := s.recordScan(ctx, c, tagID, *petID, *ownerID, pet.Name, pet.Sex, scanSource(c.Query("s")))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"state": "active", "scan_id": scanID, "scan_token": s.scanToken(scanID), "pet": pet})
}

func (s *Server) recordScan(ctx context.Context, c *fiber.Ctx, tagID, petID, ownerID, petName, petSex, source string) (string, error) {
	ipHash := s.Signer.HashIP(c.IP())
	// recarregar a página não gera novo evento nem nova notificação
	var existing string
	err := s.DB.QueryRow(ctx, `SELECT id FROM scan_events WHERE tag_id=$1 AND ip_hash=$2 AND created_at > $3 ORDER BY created_at DESC LIMIT 1`,
		tagID, ipHash, s.Now().Add(-scanReuseWindow)).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var recent int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM scan_events WHERE tag_id=$1 AND created_at > now()-interval '1 hour'`, tagID).Scan(&recent); err != nil {
		return "", err
	}
	suspicious := recent >= suspiciousScansHour
	ua := c.Get("User-Agent")
	if len(ua) > 300 {
		ua = ua[:300]
	}
	if isBot(ua) {
		suspicious = true
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var scanID string
	if err := tx.QueryRow(ctx, `INSERT INTO scan_events(tag_id, pet_id, owner_id, source, ip_hash, user_agent, suspicious)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, tagID, petID, ownerID, source, ipHash, ua, suspicious).Scan(&scanID); err != nil {
		return "", err
	}
	if !suspicious && s.alertsEnabled(ctx, tx, ownerID) {
		var wantNoLoc bool
		var email string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(np.notify_scan_without_location, true), u.email FROM users u
			LEFT JOIN notification_preferences np ON np.user_id=u.id WHERE u.id=$1`, ownerID).Scan(&wantNoLoc, &email); err != nil {
			return "", err
		}
		var recentNotice bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM notification_logs WHERE template='scan_no_location'
			AND payload->>'tag_id'=$1 AND created_at > $2 AND status <> 'CANCELLED')`, tagID, s.Now().Add(-noLocationThrottle)).Scan(&recentNotice); err != nil {
			return "", err
		}
		if wantNoLoc && !recentNotice {
			payload := map[string]any{"pet_name": petName, "pet_sex": petSex, "when": fmtWhen(s.Now()), "tag_id": tagID,
				"panel_url": s.Cfg.PublicBaseURL + "/app/leituras"}
			if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &ownerID, Channel: notify.Email, Template: "scan_no_location",
				Recipient: email, SendAt: s.Now().Add(noLocationDelay), DedupeKey: "scan_noloc:" + scanID, Payload: payload}); err != nil {
				return "", err
			}
			if err := s.enqueuePush(ctx, tx, ownerID, "scan_no_location", payload, "scan_noloc:"+scanID, s.Now().Add(noLocationDelay)); err != nil {
				return "", err
			}
		}
	}
	return scanID, tx.Commit(ctx)
}

func isBot(ua string) bool {
	l := strings.ToLower(ua)
	if l == "" {
		return true
	}
	for _, b := range []string{"bot", "crawler", "spider", "curl/", "wget", "python-requests", "headless", "facebookexternalhit", "whatsapp/", "slurp", "preview"} {
		if strings.Contains(l, b) {
			return true
		}
	}
	return false
}

// alertsEnabled: se a configuração exigir assinatura ativa, só envia alertas para assinantes.
func (s *Server) alertsEnabled(ctx context.Context, db pgx.Tx, ownerID string) bool {
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT value FROM app_settings WHERE key='billing'`).Scan(&raw); err != nil {
		return true
	}
	var cfg struct {
		Require bool `json:"require_subscription_for_alerts"`
	}
	if json.Unmarshal(raw, &cfg) != nil || !cfg.Require {
		return true
	}
	var ok bool
	_ = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1 AND status='AUTHORIZED')`, ownerID).Scan(&ok)
	return ok
}

type scanRef struct {
	ID, TagID, OwnerID, Status string
	PetID                      *string
	Suspicious                 bool
	CreatedAt                  time.Time
}

func (s *Server) loadScan(ctx context.Context, c *fiber.Ctx, token string) (*scanRef, error) {
	id, err := paramUUID(c, "id")
	if err != nil {
		return nil, err
	}
	if !s.Signer.Verify(token, "scan", id) {
		return nil, apiErr(403, "invalid_token", "leitura inválida; recarregue a página")
	}
	var r scanRef
	var owner *string
	err = s.DB.QueryRow(ctx, `SELECT id, tag_id, owner_id, pet_id, location_status, suspicious, created_at FROM scan_events WHERE id=$1`, id).
		Scan(&r.ID, &r.TagID, &owner, &r.PetID, &r.Status, &r.Suspicious, &r.CreatedAt)
	if err != nil || owner == nil {
		return nil, apiErr(404, "not_found", "leitura não encontrada")
	}
	r.OwnerID = *owner
	if s.Now().Sub(r.CreatedAt) > scanLocationWindow {
		return nil, apiErr(410, "expired", "esta leitura expirou; recarregue a página")
	}
	return &r, nil
}

type locationReq struct {
	Token      string   `json:"token"`
	Latitude   float64  `json:"latitude"`
	Longitude  float64  `json:"longitude"`
	Accuracy   *float64 `json:"accuracy"`
	Method     string   `json:"method"` // GPS | MANUAL
	CapturedAt *int64   `json:"captured_at"` // epoch ms informado pelo navegador
	Consent    bool     `json:"consent"`
}

// PrecisionLevel classifica a precisão. Coordenadas imprecisas nunca são apresentadas como precisas.
func PrecisionLevel(method string, acc *float64) string {
	if method == "MANUAL" {
		return "MANUAL"
	}
	switch {
	case acc == nil:
		return "LOW"
	case *acc <= 50:
		return "HIGH"
	case *acc <= 500:
		return "MEDIUM"
	default:
		return "LOW"
	}
}

func precisionLabel(level string, acc *float64) string {
	switch level {
	case "MANUAL":
		return "aproximada — ponto marcado manualmente no mapa por quem encontrou"
	case "HIGH":
		return fmt.Sprintf("alta (±%.0f m)", *acc)
	case "MEDIUM":
		return fmt.Sprintf("média (±%.0f m)", *acc)
	}
	if acc != nil {
		return fmt.Sprintf("BAIXA (±%.0f m) — trate como região aproximada", *acc)
	}
	return "desconhecida — trate como região aproximada"
}

func (s *Server) publicLocation(c *fiber.Ctx) error {
	var r locationReq
	if err := bind(c, &r); err != nil {
		return err
	}
	v := newV()
	if !r.Consent {
		v.add("consent", "é necessário autorizar o compartilhamento")
	}
	if math.IsNaN(r.Latitude) || r.Latitude < -90 || r.Latitude > 90 {
		v.add("latitude", "inválida")
	}
	if math.IsNaN(r.Longitude) || r.Longitude < -180 || r.Longitude > 180 {
		v.add("longitude", "inválida")
	}
	if r.Latitude == 0 && r.Longitude == 0 {
		v.add("latitude", "coordenada inválida")
	}
	v.oneOf("method", r.Method, "GPS", "MANUAL")
	if r.Accuracy != nil && (math.IsNaN(*r.Accuracy) || *r.Accuracy < 0 || *r.Accuracy > 1e6) {
		v.add("accuracy", "inválida")
	}
	if r.Method == "MANUAL" {
		r.Accuracy = nil
	}
	if err := v.err(); err != nil {
		return err
	}
	ctx := c.UserContext()
	scan, err := s.loadScan(ctx, c, r.Token)
	if err != nil {
		return err
	}
	var captured *time.Time
	if r.CapturedAt != nil {
		t := time.UnixMilli(*r.CapturedAt)
		if d := s.Now().Sub(t); d < 10*time.Minute && d > -10*time.Minute {
			captured = &t
		}
	}
	level := PrecisionLevel(r.Method, r.Accuracy)
	lat := math.Round(r.Latitude*1e6) / 1e6
	lng := math.Round(r.Longitude*1e6) / 1e6

	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// serializa envios do mesmo evento
	if _, err := tx.Exec(ctx, `SELECT 1 FROM scan_events WHERE id=$1 FOR UPDATE`, scan.ID); err != nil {
		return err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM location_events WHERE scan_event_id=$1`, scan.ID).Scan(&n); err != nil {
		return err
	}
	if n >= maxLocationsPerScan {
		return apiErr(429, "too_many", "limite de envios para esta leitura atingido")
	}
	ipHash := s.Signer.HashIP(c.IP())
	if _, err := tx.Exec(ctx, `INSERT INTO consent_records(subject_type, scan_event_id, purpose, granted, policy_version, ip_hash)
		VALUES ('VISITOR',$1,'LOCATION_SHARE',true,$2,$3)`, scan.ID, s.policyVersion(ctx, "location"), ipHash); err != nil {
		return err
	}
	var locID string
	var createdAt time.Time
	if err := tx.QueryRow(ctx, `INSERT INTO location_events(scan_event_id, tag_id, pet_id, owner_id, latitude, longitude, accuracy_m, method, precision_level, captured_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id, created_at`,
		scan.ID, scan.TagID, scan.PetID, scan.OwnerID, lat, lng, r.Accuracy, r.Method, level, captured).Scan(&locID, &createdAt); err != nil {
		return err
	}
	newStatus := "GRANTED"
	if r.Method == "MANUAL" {
		newStatus = "MANUAL"
	}
	if _, err := tx.Exec(ctx, `UPDATE scan_events SET location_status=$2 WHERE id=$1`, scan.ID, newStatus); err != nil {
		return err
	}
	// a leitura agora tem localização: cancela o aviso "sem localização"
	if err := notify.CancelPrefix(ctx, tx, "scan_noloc:"+scan.ID); err != nil {
		return err
	}
	if !scan.Suspicious && s.alertsEnabled(ctx, tx, scan.OwnerID) {
		if err := s.enqueueLocationAlerts(ctx, tx, scan, locID, lat, lng, r.Accuracy, level, r.Method, createdAt); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"registered": true, "location_id": locID, "precision_level": level})
}

func (s *Server) enqueueLocationAlerts(ctx context.Context, tx pgx.Tx, scan *scanRef, locID string, lat, lng float64, acc *float64, level, method string, when time.Time) error {
	var email, petName, petSex string
	var waEnabled bool
	var waPhone *string
	if err := tx.QueryRow(ctx, `SELECT u.email, COALESCE(p.name,'seu pet'), COALESCE(p.sex,''),
		COALESCE(np.whatsapp_enabled AND np.whatsapp_opt_in_at IS NOT NULL, false), np.whatsapp_phone
		FROM users u LEFT JOIN pets p ON p.id=$2 LEFT JOIN notification_preferences np ON np.user_id=u.id WHERE u.id=$1`,
		scan.OwnerID, scan.PetID).Scan(&email, &petName, &petSex, &waEnabled, &waPhone); err != nil {
		return err
	}
	methodLabel := "GPS do celular de quem encontrou"
	if method == "MANUAL" {
		methodLabel = "informada manualmente no mapa"
	}
	payload := map[string]any{
		"pet_name": petName, "pet_sex": petSex, "when": fmtWhen(when),
		"lat": fmt.Sprintf("%.6f", lat), "lng": fmt.Sprintf("%.6f", lng),
		"accuracy": precisionLabel(level, acc), "method": methodLabel,
		"map_url":   fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%.6f,%.6f", lat, lng),
		"panel_url": s.Cfg.PublicBaseURL + "/app/mapa?loc=" + locID,
	}
	if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &scan.OwnerID, Channel: notify.Email, Template: "location_shared",
		Recipient: email, Payload: payload, DedupeKey: "loc:" + locID + ":email"}); err != nil {
		return err
	}
	// Sem assinatura o mapa do painel fica travado: o push abre direto o Google Maps.
	pushPayload := payload
	if full, err := s.hasFullAccess(ctx, scan.OwnerID); err != nil {
		return err
	} else if !full {
		pushPayload = map[string]any{}
		for k, v := range payload {
			pushPayload[k] = v
		}
		pushPayload["panel_url"] = payload["map_url"]
	}
	if err := s.enqueuePush(ctx, tx, scan.OwnerID, "location_shared", pushPayload, "loc:"+locID, time.Time{}); err != nil {
		return err
	}
	if waEnabled && waPhone != nil && s.whatsAppConfigured() {
		if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &scan.OwnerID, Channel: notify.WhatsApp, Template: "location_shared",
			Recipient: *waPhone, Payload: payload, DedupeKey: "loc:" + locID + ":wa"}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) publicLocationStatus(c *fiber.Ctx) error {
	var r struct {
		Token  string `json:"token"`
		Status string `json:"status"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	v := newV()
	v.oneOf("status", r.Status, "DENIED", "UNAVAILABLE", "TIMEOUT", "ERROR")
	if err := v.err(); err != nil {
		return err
	}
	ctx := c.UserContext()
	scan, err := s.loadScan(ctx, c, r.Token)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `UPDATE scan_events SET location_status=$2 WHERE id=$1 AND location_status='PENDING'`, scan.ID, r.Status); err != nil {
		return err
	}
	if r.Status == "DENIED" {
		if _, err := s.DB.Exec(ctx, `INSERT INTO consent_records(subject_type, scan_event_id, purpose, granted, policy_version, ip_hash)
			VALUES ('VISITOR',$1,'LOCATION_SHARE',false,$2,$3)`, scan.ID, s.policyVersion(ctx, "location"), s.Signer.HashIP(c.IP())); err != nil {
			return err
		}
	}
	return c.JSON(fiber.Map{"recorded": true})
}

// publicContact devolve o link de WhatsApp/ligação. O telefone só sai mediante leitura válida.
func (s *Server) publicContact(c *fiber.Ctx) error {
	ctx := c.UserContext()
	scan, err := s.loadScan(ctx, c, c.Query("token"))
	if err != nil {
		return err
	}
	kind := c.Query("kind", "whatsapp")
	if scan.PetID == nil {
		return errNotFound
	}
	var name string
	var phone *string
	var wa, call bool
	if err := s.DB.QueryRow(ctx, `SELECT p.name, pp.contact_phone, pp.show_whatsapp, pp.show_call FROM pets p JOIN pet_profiles pp ON pp.pet_id=p.id WHERE p.id=$1`,
		*scan.PetID).Scan(&name, &phone, &wa, &call); err != nil {
		return notFoundIf(err)
	}
	if phone == nil {
		return errNotFound
	}
	switch kind {
	case "whatsapp":
		if !wa {
			return errNotFound
		}
		msg := fmt.Sprintf("Olá! Encontrei %s pela identificação PETGPS e quero ajudar a devolvê-lo(a).", name)
		return c.JSON(fiber.Map{"url": "https://wa.me/" + *phone + "?text=" + url.QueryEscape(msg)})
	case "call":
		if !call {
			return errNotFound
		}
		return c.JSON(fiber.Map{"url": "tel:+" + *phone})
	}
	return errNotFound
}

func (s *Server) publicPartnerByRef(c *fiber.Ctx) error {
	ref := strings.ToUpper(strings.TrimSpace(c.Params("ref")))
	var name string
	var city, state *string
	err := s.DB.QueryRow(c.UserContext(), `SELECT name, city, state FROM partners WHERE referral_code=$1 AND status='ACTIVE' AND deleted_at IS NULL`, ref).
		Scan(&name, &city, &state)
	if err != nil {
		return notFoundIf(err)
	}
	return c.JSON(fiber.Map{"name": name, "city": city, "state": state, "referral_code": ref})
}
