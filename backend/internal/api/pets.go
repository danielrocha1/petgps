package api

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"petgps/internal/security"
)

type petProfileIn struct {
	PhysicalTraits    string  `json:"physical_traits"`
	Behavior          string  `json:"behavior"`
	MedicalInfo       string  `json:"medical_info"`
	MedicalInfoPublic bool    `json:"medical_info_public"`
	MedicalCritical   bool    `json:"medical_critical"`
	Notes             string  `json:"notes"`
	PublicMessage     string  `json:"public_message"`
	ContactPhone      *string `json:"contact_phone"`
	ShowWhatsApp      bool    `json:"show_whatsapp"`
	ShowCall          bool    `json:"show_call"`
}

type petIn struct {
	Name      string       `json:"name"`
	Species   string       `json:"species"`
	Breed     *string      `json:"breed"`
	Sex       string       `json:"sex"`
	BirthDate *string      `json:"birth_date"`
	Size      *string      `json:"size"`
	Color     *string      `json:"color"`
	Profile   petProfileIn `json:"profile"`
}

func (in *petIn) validate() error {
	v := newV()
	v.str("name", &in.Name, 1, 80)
	if in.Species == "" {
		in.Species = "DOG"
	}
	v.oneOf("species", in.Species, "DOG", "CAT", "OTHER")
	if in.Sex == "" {
		in.Sex = "UNKNOWN"
	}
	v.oneOf("sex", in.Sex, "MALE", "FEMALE", "UNKNOWN")
	v.optStr("breed", &in.Breed, 80)
	v.optStr("color", &in.Color, 80)
	v.optStr("size", &in.Size, 10)
	if in.Size != nil {
		v.oneOf("size", *in.Size, "SMALL", "MEDIUM", "LARGE", "GIANT")
	}
	v.date("birth_date", &in.BirthDate)
	p := &in.Profile
	v.str("profile.physical_traits", &p.PhysicalTraits, 0, 1000)
	v.str("profile.behavior", &p.Behavior, 0, 1000)
	v.str("profile.medical_info", &p.MedicalInfo, 0, 2000)
	v.str("profile.notes", &p.Notes, 0, 2000)
	v.str("profile.public_message", &p.PublicMessage, 0, 500)
	v.phone("profile.contact_phone", &p.ContactPhone)
	if (p.ShowWhatsApp || p.ShowCall) && p.ContactPhone == nil {
		v.add("profile.contact_phone", "informe o telefone para WhatsApp/ligação")
	}
	return v.err()
}

func (s *Server) insertPet(ctx context.Context, tx pgx.Tx, ownerID string, partnerID *string, in petIn) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO pets(owner_id, partner_id, name, species, breed, sex, birth_date, size, color)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		ownerID, partnerID, in.Name, in.Species, in.Breed, in.Sex, in.BirthDate, in.Size, in.Color).Scan(&id)
	if err != nil {
		return "", err
	}
	p := in.Profile
	_, err = tx.Exec(ctx, `INSERT INTO pet_profiles(pet_id, physical_traits, behavior, medical_info, medical_info_public, medical_critical,
		notes, public_message, contact_phone, show_whatsapp, show_call) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		id, p.PhysicalTraits, p.Behavior, p.MedicalInfo, p.MedicalInfoPublic, p.MedicalCritical, p.Notes, p.PublicMessage,
		p.ContactPhone, p.ShowWhatsApp, p.ShowCall)
	return id, err
}

func (s *Server) photoURL(key *string) *string {
	if key == nil || *key == "" {
		return nil
	}
	u := s.Store.URL(*key)
	return &u
}

// attachPhotos troca, em cada item, a chave interna da foto (keyField) pela URL pública (urlField).
func (s *Server) attachPhotos(items []map[string]any, keyField, urlField string) {
	for _, it := range items {
		k, _ := it[keyField].(string)
		it[urlField] = s.photoURL(&k)
		delete(it, keyField)
	}
}

// ---------------------------------------------------------------- Tutor

func (s *Server) listMyPets(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	items, err := s.queryList(c.UserContext(), `
		SELECT p.id, p.name, p.species, p.breed, p.sex, p.birth_date, p.size, p.color, p.status, p.lost_since, p.photo_key, p.created_at,
		  (SELECT count(*) FROM nfc_tags t WHERE t.pet_id=p.id AND t.status='ACTIVE') AS active_tags,
		  (SELECT max(created_at) FROM scan_events se WHERE se.pet_id=p.id) AS last_scan_at
		FROM pets p WHERE p.owner_id=$1 AND p.deleted_at IS NULL ORDER BY p.created_at`, p.UserID)
	if err != nil {
		return err
	}
	s.attachPhotos(items, "photo_key", "photo_url")
	return c.JSON(fiber.Map{"items": items})
}

func (s *Server) createMyPet(c *fiber.Ctx) error {
	var in petIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := checkPetLimit(ctx, tx, p.UserID); err != nil {
		return err
	}
	id, err := s.insertPet(ctx, tx, p.UserID, nil, in)
	if err != nil {
		return err
	}
	s.audit(c, tx, "pet.created", "pet", id, nil)
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.petDetail(c, id, p.UserID, 201)
}

// ownedPet garante que o animal pertence ao tutor (isolamento por dono).
func (s *Server) ownedPet(ctx context.Context, petID, ownerID string) error {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT true FROM pets WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL`, petID, ownerID).Scan(&ok)
	return notFoundIf(err)
}

func (s *Server) getMyPet(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	return s.petDetail(c, id, mustPrincipal(c).UserID, 200)
}

func (s *Server) petDetail(c *fiber.Ctx, petID, ownerID string, status int) error {
	ctx := c.UserContext()
	rows, err := s.queryList(ctx, `
		SELECT p.id, p.name, p.species, p.breed, p.sex, p.birth_date::text AS birth_date, p.size, p.color, p.status, p.lost_since, p.lost_report, p.lost_report_public, p.photo_key,
		  p.created_at, p.updated_at, pp.physical_traits, pp.behavior, pp.medical_info, pp.medical_info_public, pp.medical_critical,
		  pp.notes, pp.public_message, pp.contact_phone, pp.show_whatsapp, pp.show_call
		FROM pets p JOIN pet_profiles pp ON pp.pet_id=p.id
		WHERE p.id=$1 AND p.owner_id=$2 AND p.deleted_at IS NULL`, petID, ownerID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errNotFound
	}
	pet := rows[0]
	k, _ := pet["photo_key"].(string)
	pet["photo_url"] = s.photoURL(&k)
	delete(pet, "photo_key")
	tags, err := s.queryList(ctx, `SELECT id, public_code, status, activated_at FROM nfc_tags WHERE pet_id=$1 ORDER BY activated_at DESC NULLS LAST`, petID)
	if err != nil {
		return err
	}
	for _, t := range tags {
		code, _ := t["public_code"].(string)
		t["display_code"] = security.FormatPublicCode(code)
		t["public_url"] = s.Cfg.PublicBaseURL + "/p/" + security.FormatPublicCode(code)
	}
	pet["tags"] = tags
	if pet["photos"], err = s.petGallery(ctx, petID); err != nil {
		return err
	}
	return c.Status(status).JSON(pet)
}

func (s *Server) updateMyPet(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var in petIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE pets SET name=$3, species=$4, breed=$5, sex=$6, birth_date=$7, size=$8, color=$9, updated_at=now()
		WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL`,
		id, p.UserID, in.Name, in.Species, in.Breed, in.Sex, in.BirthDate, in.Size, in.Color)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	pr := in.Profile
	if _, err := tx.Exec(ctx, `UPDATE pet_profiles SET physical_traits=$2, behavior=$3, medical_info=$4, medical_info_public=$5,
		medical_critical=$6, notes=$7, public_message=$8, contact_phone=$9, show_whatsapp=$10, show_call=$11, updated_at=now() WHERE pet_id=$1`,
		id, pr.PhysicalTraits, pr.Behavior, pr.MedicalInfo, pr.MedicalInfoPublic, pr.MedicalCritical, pr.Notes, pr.PublicMessage,
		pr.ContactPhone, pr.ShowWhatsApp, pr.ShowCall); err != nil {
		return err
	}
	s.audit(c, tx, "pet.updated", "pet", id, nil)
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.petDetail(c, id, p.UserID, 200)
}

var allowedImageTypes = map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}

func (s *Server) uploadPetPhoto(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	if err := s.ownedPet(ctx, id, p.UserID); err != nil {
		return err
	}
	data, ct, ext, err := readUploadedImage(c)
	if err != nil {
		return err
	}
	key := newPhotoKey(id, ext)
	if err := s.Store.Put(ctx, key, data, ct); err != nil {
		return err
	}
	var old *string
	if err := s.DB.QueryRow(ctx, `UPDATE pets p SET photo_key=$2, updated_at=now() FROM pets o
		WHERE p.id=$1 AND o.id=p.id RETURNING o.photo_key`, id, key).Scan(&old); err != nil {
		return err
	}
	if old != nil && *old != "" {
		if err := s.Store.Delete(ctx, *old); err != nil {
			s.Log.Warn("falha ao remover foto antiga", "key", *old, "err", err)
		}
	}
	return c.JSON(fiber.Map{"photo_url": s.Store.URL(key)})
}

// staffUploadPetPhoto: foto enviada por quem vende (admin ou parceiro), junto com a venda. Só para clientes da própria
// venda direta ou da própria clínica, e só enquanto o animal não tem foto: a escolhida pelo tutor não é trocada.
func (s *Server) staffUploadPetPhoto(partner bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, err := paramUUID(c, "id")
		if err != nil {
			return err
		}
		ctx := c.UserContext()
		var hasPhoto bool
		if partner {
			err = s.DB.QueryRow(ctx, `SELECT COALESCE(p.photo_key,'')<>'' FROM pets p JOIN users u ON u.id=p.owner_id
				WHERE p.id=$1 AND p.deleted_at IS NULL AND u.deleted_at IS NULL AND u.origin_partner_id=$2`, id, pid(c)).Scan(&hasPhoto)
		} else {
			err = s.DB.QueryRow(ctx, `SELECT COALESCE(p.photo_key,'')<>'' FROM pets p JOIN users u ON u.id=p.owner_id
				WHERE p.id=$1 AND p.deleted_at IS NULL AND u.deleted_at IS NULL AND u.role='CUSTOMER'
				  AND (u.origin_partner_id IS NULL OR u.sold_directly)`, id).Scan(&hasPhoto)
		}
		if err != nil {
			return notFoundIf(err)
		}
		errHasPhoto := apiErr(409, "photo_exists", "este animal já tem foto; só o tutor pode trocá-la")
		if hasPhoto {
			return errHasPhoto
		}
		data, ct, ext, err := readUploadedImage(c)
		if err != nil {
			return err
		}
		key := newPhotoKey(id, ext)
		if err := s.Store.Put(ctx, key, data, ct); err != nil {
			return err
		}
		tag, err := s.DB.Exec(ctx, `UPDATE pets SET photo_key=$2, updated_at=now() WHERE id=$1 AND COALESCE(photo_key,'')=''`, id, key)
		if err != nil || tag.RowsAffected() == 0 { // o tutor enviou a dele neste meio-tempo
			if derr := s.Store.Delete(ctx, key); derr != nil {
				s.Log.Warn("falha ao remover foto não usada", "key", key, "err", derr)
			}
			if err != nil {
				return err
			}
			return errHasPhoto
		}
		s.audit(c, nil, "pet.photo_added_by_staff", "pet", id, nil)
		return c.JSON(fiber.Map{"photo_url": s.Store.URL(key)})
	}
}

func (s *Server) setPetStatus(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var r struct {
		Status string `json:"status"`
		// Relato da perda (como, onde, quando). Só vale para LOST; ao sair de LOST é apagado.
		LostReport       string `json:"lost_report"`
		LostReportPublic *bool  `json:"lost_report_public"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	v := newV()
	v.oneOf("status", r.Status, "ACTIVE", "LOST", "FOUND", "INACTIVE")
	v.str("lost_report", &r.LostReport, 0, 1000)
	if err := v.err(); err != nil {
		return err
	}
	public := r.LostReportPublic == nil || *r.LostReportPublic
	if r.Status != "LOST" {
		r.LostReport, public = "", true
	}
	p := mustPrincipal(c)
	tag, err := s.DB.Exec(c.UserContext(), `UPDATE pets SET status=$3,
		lost_since = CASE WHEN $3='LOST' THEN COALESCE(lost_since, now()) ELSE NULL END,
		lost_report=$4, lost_report_public=$5, updated_at=now()
		WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL`, id, p.UserID, r.Status, r.LostReport, public)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	s.audit(c, nil, "pet.status_changed", "pet", id, map[string]any{"status": r.Status})
	return c.JSON(fiber.Map{"status": r.Status})
}

func (s *Server) deleteMyPet(c *fiber.Ctx) error {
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
	tag, err := tx.Exec(ctx, `UPDATE pets SET deleted_at=now(), status='INACTIVE', updated_at=now() WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL`, id, p.UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	// tags do animal deixam de exibir o perfil
	if _, err := tx.Exec(ctx, `WITH t AS (UPDATE nfc_tags SET status='RETIRED', updated_at=now() WHERE pet_id=$1 AND status IN ('ACTIVE','BLOCKED','LOST') RETURNING id)
		INSERT INTO tag_activations(tag_id, pet_id, owner_id, actor_id, action, reason) SELECT id, $1, $2, $2, 'RETIRED', 'animal removido' FROM t`, id, p.UserID); err != nil {
		return err
	}
	s.audit(c, tx, "pet.deleted", "pet", id, nil)
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.SendStatus(204)
}

// ---------------------------------------------------------------- Contatos de emergência

type contactIn struct {
	PetID        *string `json:"pet_id"`
	Name         string  `json:"name"`
	Phone        *string `json:"phone"`
	Relationship string  `json:"relationship"`
	ShowPublic   bool    `json:"show_public"`
}

func (s *Server) validateContact(c *fiber.Ctx, in *contactIn, ownerID string) error {
	v := newV()
	v.str("name", &in.Name, 2, 120)
	v.str("relationship", &in.Relationship, 0, 60)
	v.phone("phone", &in.Phone)
	if in.Phone == nil {
		v.add("phone", "obrigatório")
	}
	if in.PetID != nil {
		if !uuidRe.MatchString(*in.PetID) || s.ownedPet(c.UserContext(), *in.PetID, ownerID) != nil {
			v.add("pet_id", "animal inválido")
		}
	}
	return v.err()
}

func (s *Server) listContacts(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT id, pet_id, name, phone, relationship, show_public, created_at
		FROM emergency_contacts WHERE owner_id=$1 ORDER BY created_at`, mustPrincipal(c).UserID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

func (s *Server) createContact(c *fiber.Ctx) error {
	var in contactIn
	if err := bind(c, &in); err != nil {
		return err
	}
	p := mustPrincipal(c)
	if err := s.validateContact(c, &in, p.UserID); err != nil {
		return err
	}
	var id string
	if err := s.DB.QueryRow(c.UserContext(), `INSERT INTO emergency_contacts(owner_id, pet_id, name, phone, relationship, show_public)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, p.UserID, in.PetID, in.Name, *in.Phone, in.Relationship, in.ShowPublic).Scan(&id); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (s *Server) updateContact(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var in contactIn
	if err := bind(c, &in); err != nil {
		return err
	}
	p := mustPrincipal(c)
	if err := s.validateContact(c, &in, p.UserID); err != nil {
		return err
	}
	tag, err := s.DB.Exec(c.UserContext(), `UPDATE emergency_contacts SET pet_id=$3, name=$4, phone=$5, relationship=$6, show_public=$7, updated_at=now()
		WHERE id=$1 AND owner_id=$2`, id, p.UserID, in.PetID, in.Name, *in.Phone, in.Relationship, in.ShowPublic)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return c.JSON(fiber.Map{"id": id})
}

func (s *Server) deleteContact(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(c.UserContext(), `DELETE FROM emergency_contacts WHERE id=$1 AND owner_id=$2`, id, mustPrincipal(c).UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return c.SendStatus(204)
}

// ---------------------------------------------------------------- Visão geral do tutor

func (s *Server) customerOverview(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	ctx := c.UserContext()
	var pets, activeTags, scans30, locs30 int
	if err := s.DB.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM pets WHERE owner_id=$1 AND deleted_at IS NULL),
		(SELECT count(*) FROM nfc_tags WHERE owner_id=$1 AND status='ACTIVE'),
		(SELECT count(*) FROM scan_events WHERE owner_id=$1 AND created_at > now()-interval '30 days'),
		(SELECT count(*) FROM location_events WHERE owner_id=$1 AND created_at > now()-interval '30 days')`, p.UserID).
		Scan(&pets, &activeTags, &scans30, &locs30); err != nil {
		return err
	}
	latest, err := s.queryList(ctx, `SELECT l.id, l.latitude, l.longitude, l.accuracy_m, l.method, l.precision_level, l.created_at, pt.name AS pet_name, pt.photo_key AS pet_photo_key
		FROM location_events l LEFT JOIN pets pt ON pt.id=l.pet_id WHERE l.owner_id=$1 ORDER BY l.created_at DESC LIMIT 5`, p.UserID)
	if err != nil {
		return err
	}
	s.attachPhotos(latest, "pet_photo_key", "pet_photo_url")
	var subStatus, planName *string
	err = s.DB.QueryRow(ctx, `SELECT s.status, sp.name FROM subscriptions s JOIN subscription_plans sp ON sp.id=s.plan_id
		WHERE s.user_id=$1 ORDER BY (s.status IN ('AUTHORIZED','PAUSED')) DESC, s.created_at DESC LIMIT 1`, p.UserID).Scan(&subStatus, &planName)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	full, err := s.hasFullAccess(ctx, p.UserID)
	if err != nil {
		return err
	}
	if !full {
		// Sem assinatura ativa: leituras e localizações ficam de fora do painel.
		scans30, locs30, latest = 0, 0, []map[string]any{}
	}
	return c.JSON(fiber.Map{
		"pets": pets, "pet_limit": PetLimit, "active_tags": activeTags, "scans_30d": scans30, "locations_30d": locs30,
		"latest_locations": latest, "subscription_status": subStatus, "plan_name": planName,
		"email_verified": p.EmailVerified, "full_access": full,
	})
}
