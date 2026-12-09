package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"petgps/internal/notify"
	"petgps/internal/security"
)

// Todas as consultas deste arquivo filtram por partnerID obtido do Principal (sessão),
// nunca de parâmetros da requisição — garantia de isolamento entre parceiros.

func pid(c *fiber.Ctx) string { return *mustPrincipal(c).PartnerID }

func (s *Server) partnerDashboard(c *fiber.Ctx) error {
	ctx := c.UserContext()
	id := pid(c)
	var name, ref string
	if err := s.DB.QueryRow(ctx, `SELECT name, referral_code FROM partners WHERE id=$1`, id).Scan(&name, &ref); err != nil {
		return err
	}
	var customers, pets, tagsAvail, tagsActive, subsActive int
	var salesMonth, commPending int64
	if err := s.DB.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM users WHERE origin_partner_id=$1 AND deleted_at IS NULL),
		(SELECT count(*) FROM pets WHERE partner_id=$1 AND deleted_at IS NULL),
		(SELECT count(*) FROM nfc_tags WHERE partner_id=$1 AND status IN ('AVAILABLE','IN_STOCK','ACTIVATION_PENDING')),
		(SELECT count(*) FROM nfc_tags WHERE partner_id=$1 AND status='ACTIVE'),
		(SELECT count(*) FROM subscriptions WHERE partner_id=$1 AND status='AUTHORIZED'),
		(SELECT COALESCE(sum(amount_cents),0) FROM partner_sales WHERE partner_id=$1 AND created_at >= date_trunc('month', now())),
		(SELECT COALESCE(sum(amount_cents),0) FROM partner_commissions WHERE partner_id=$1 AND status IN ('PENDING','APPROVED'))`, id).
		Scan(&customers, &pets, &tagsAvail, &tagsActive, &subsActive, &salesMonth, &commPending); err != nil {
		return err
	}
	daily, err := s.queryList(ctx, `SELECT d::date AS day,
		(SELECT count(*) FROM tag_activations ta JOIN nfc_tags t ON t.id=ta.tag_id
		   WHERE t.partner_id=$1 AND ta.action='ACTIVATED' AND ta.created_at >= d AND ta.created_at < d + interval '1 day') AS activations,
		(SELECT count(*) FROM users WHERE origin_partner_id=$1 AND created_at >= d AND created_at < d + interval '1 day') AS customers,
		(SELECT COALESCE(sum(amount_cents),0) FROM partner_sales WHERE partner_id=$1 AND created_at >= d AND created_at < d + interval '1 day') AS sales_cents
		FROM generate_series(date_trunc('day', now()) - interval '29 days', date_trunc('day', now()), interval '1 day') d ORDER BY d`, id)
	if err != nil {
		return err
	}
	// ativações recentes: apenas dados operacionais de clientes do próprio parceiro
	recent, err := s.queryList(ctx, `SELECT t.public_code, t.activated_at, p.name AS pet_name, u.name AS owner_name
		FROM nfc_tags t JOIN users u ON u.id=t.owner_id AND u.origin_partner_id=$1 LEFT JOIN pets p ON p.id=t.pet_id
		WHERE t.partner_id=$1 AND t.status='ACTIVE' ORDER BY t.activated_at DESC LIMIT 6`, id)
	if err != nil {
		return err
	}
	for _, it := range recent {
		code, _ := it["public_code"].(string)
		it["display_code"] = security.FormatPublicCode(code)
		delete(it, "public_code")
	}
	return c.JSON(fiber.Map{
		"daily": daily, "recent_activations": recent,
		"partner_name": name, "referral_code": ref,
		"customers": customers, "pets": pets, "tags_available": tagsAvail, "tags_active": tagsActive,
		"subscriptions_active": subsActive, "sales_month_cents": salesMonth, "commissions_open_cents": commPending,
	})
}

func (s *Server) partnerCustomers(c *fiber.Ctx) error {
	return s.listSaleCustomers(c, "u.origin_partner_id=$1", pid(c))
}

// listSaleCustomers lista tutores de um canal de venda (parceiro ou venda direta).
func (s *Server) listSaleCustomers(c *fiber.Ctx, cond string, args ...any) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	cond += " AND u.role='CUSTOMER' AND u.deleted_at IS NULL"
	if pg.Q != "" {
		args = append(args, likeQ(pg.Q))
		cond += fmt.Sprintf(" AND (u.name ILIKE $%d OR u.email ILIKE $%d)", len(args), len(args))
	}
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM users u WHERE `+cond, args...).Scan(&total); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT u.id, u.name, u.email, u.phone, u.created_at, u.email_verified_at IS NOT NULL AS email_verified,
		(SELECT count(*) FROM pets p WHERE p.owner_id=u.id AND p.deleted_at IS NULL) AS pets,
		(SELECT count(*) FROM nfc_tags t WHERE t.owner_id=u.id AND t.status='ACTIVE') AS active_tags,
		(SELECT status FROM subscriptions s WHERE s.user_id=u.id ORDER BY created_at DESC LIMIT 1) AS subscription_status
		FROM users u WHERE %s ORDER BY u.created_at DESC LIMIT $%d OFFSET $%d`, cond, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	return listResponse(c, items, total, pg)
}

// partnerCustomer garante que o cliente pertence ao parceiro.
func (s *Server) partnerCustomer(ctx context.Context, partnerID, userID string) error {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT true FROM users WHERE id=$1 AND origin_partner_id=$2 AND role='CUSTOMER' AND deleted_at IS NULL`, userID, partnerID).Scan(&ok)
	return notFoundIf(err)
}

func (s *Server) partnerCreateCustomer(c *fiber.Ctx) error {
	var r struct {
		Name            string  `json:"name"`
		Email           string  `json:"email"`
		Phone           *string `json:"phone"`
		ConsentDeclared bool    `json:"consent_declared"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	v := newV()
	v.str("name", &r.Name, 2, 120)
	v.email("email", &r.Email)
	v.phone("phone", &r.Phone)
	if !r.ConsentDeclared {
		v.add("consent_declared", "confirme que o tutor autorizou o cadastro e recebeu os termos")
	}
	if err := v.err(); err != nil {
		return err
	}
	ctx := c.UserContext()
	partnerID := pid(c)
	random, _ := security.NewToken()
	hash, err := security.HashPassword(random)
	if err != nil {
		return err
	}
	// e-mail já existente NÃO é vinculado (evita que um parceiro "capture" cliente de outro)
	userID, err := s.createUser(ctx, r.Name, r.Email, hash, r.Phone, "CUSTOMER", &partnerID, c)
	if err != nil {
		return err
	}
	var partnerName string
	_ = s.DB.QueryRow(ctx, `SELECT name FROM partners WHERE id=$1`, partnerID).Scan(&partnerName)
	if err := s.sendInvite(ctx, userID, r.Email, r.Name, partnerName, "customer_invite"); err != nil {
		return err
	}
	s.audit(c, nil, "partner.customer_created", "user", userID, nil)
	return c.Status(201).JSON(fiber.Map{"id": userID})
}

// sendInvite envia link para o usuário definir a própria senha (48h).
func (s *Server) sendInvite(ctx context.Context, userID, email, name, partnerName, template string) error {
	return s.sendInviteTx(ctx, s.DB, userID, email, name, partnerName, template)
}

func (s *Server) sendInviteTx(ctx context.Context, db execer, userID, email, name, partnerName, template string) error {
	tok, err := s.issueUserToken(ctx, db, userID, "PASSWORD_RESET", 48*time.Hour)
	if err != nil {
		return err
	}
	_, err = notify.Enqueue(ctx, db, notify.Notification{UserID: &userID, Channel: notify.Email, Template: template, Recipient: email,
		Payload:   map[string]any{"name": name, "partner_name": partnerName, "link": s.Cfg.PublicBaseURL + "/redefinir-senha?token=" + tok + "&convite=1"},
		DedupeKey: template + ":" + tok[:16]})
	return err
}

func (s *Server) partnerGetCustomer(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.partnerCustomer(ctx, pid(c), id); err != nil {
		return err
	}
	return s.customerSaleDetail(c, id)
}

func (s *Server) partnerCreatePet(c *fiber.Ctx) error {
	customerID, err := paramUUID(c, "id")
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
	ctx := c.UserContext()
	partnerID := pid(c)
	if err := s.partnerCustomer(ctx, partnerID, customerID); err != nil {
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := checkPetLimit(ctx, tx, customerID); err != nil {
		return err
	}
	petID, err := s.insertPet(ctx, tx, customerID, &partnerID, in)
	if err != nil {
		return err
	}
	s.audit(c, tx, "partner.pet_created", "pet", petID, map[string]any{"customer_id": customerID})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": petID})
}

func (s *Server) partnerTags(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	args := []any{pid(c)}
	cond := "t.partner_id=$1"
	if st := c.Query("status"); st != "" {
		args = append(args, st)
		cond += " AND t.status=$2"
	}
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM nfc_tags t WHERE `+cond, args...).Scan(&total); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT t.id, t.serial, t.public_code, t.status, t.activated_at, p.name AS pet_name, u.name AS owner_name
		FROM nfc_tags t LEFT JOIN pets p ON p.id=t.pet_id
		LEFT JOIN users u ON u.id=t.owner_id AND u.origin_partner_id=t.partner_id
		WHERE %s ORDER BY t.status='AVAILABLE' DESC, t.serial LIMIT $%d OFFSET $%d`, cond, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	for _, it := range items {
		code, _ := it["public_code"].(string)
		it["display_code"] = security.FormatPublicCode(code)
		// animais de clientes de outro parceiro não são identificados
		if it["owner_name"] == nil {
			it["pet_name"] = nil
		}
	}
	return listResponse(c, items, total, pg)
}

// partnerActivateTag: a clínica ativa uma tag do PRÓPRIO estoque para um animal de um cliente PRÓPRIO.
func (s *Server) partnerActivateTag(c *fiber.Ctx) error {
	var r struct {
		Code  string `json:"code"`
		PetID string `json:"pet_id"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	ctx := c.UserContext()
	partnerID := pid(c)
	p := mustPrincipal(c)
	var ownerID string
	if !uuidRe.MatchString(r.PetID) {
		return apiErr(422, "validation", "animal inválido")
	}
	err := s.DB.QueryRow(ctx, `SELECT p.owner_id FROM pets p JOIN users u ON u.id=p.owner_id
		WHERE p.id=$1 AND p.deleted_at IS NULL AND u.origin_partner_id=$2`, r.PetID, partnerID).Scan(&ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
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
	if t.PartnerID == nil || *t.PartnerID != partnerID || !activatable(t.Status) {
		return errTagUnavailable
	}
	if err := s.activateTag(ctx, tx, t, r.PetID, ownerID, p.UserID, &partnerID); err != nil {
		return err
	}
	s.audit(c, tx, "partner.tag_activated", "tag", t.ID, map[string]any{"pet_id": r.PetID})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": t.ID, "display_code": security.FormatPublicCode(t.Code)})
}

func (s *Server) partnerSales(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM partner_sales WHERE partner_id=$1`, pid(c)).Scan(&total); err != nil {
		return err
	}
	items, err := s.queryList(ctx, `SELECT ps.id, ps.kind, ps.amount_cents, ps.created_at, u.name AS customer_name,
		pc.amount_cents AS commission_cents, pc.status AS commission_status
		FROM partner_sales ps LEFT JOIN users u ON u.id=ps.customer_id LEFT JOIN partner_commissions pc ON pc.sale_id=ps.id
		WHERE ps.partner_id=$1 ORDER BY ps.created_at DESC LIMIT $2 OFFSET $3`, pid(c), pg.Limit, pg.Offset)
	if err != nil {
		return err
	}
	return listResponse(c, items, total, pg)
}

func (s *Server) partnerCommissions(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT period, status, count(*) AS sales, sum(amount_cents) AS amount_cents
		FROM partner_commissions WHERE partner_id=$1 GROUP BY period, status ORDER BY period DESC, status`, pid(c))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

func (s *Server) partnerUsers(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT u.id, u.name, u.email, u.role, u.status, u.created_at FROM partner_users pu
		JOIN users u ON u.id=pu.user_id WHERE pu.partner_id=$1 AND u.deleted_at IS NULL ORDER BY u.created_at`, pid(c))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

func (s *Server) createPartnerUser(c *fiber.Ctx, partnerID string) error {
	var r struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	v := newV()
	v.str("name", &r.Name, 2, 120)
	v.email("email", &r.Email)
	v.oneOf("role", r.Role, "PARTNER_ADMIN", "PARTNER_OPERATOR")
	if err := v.err(); err != nil {
		return err
	}
	ctx := c.UserContext()
	random, _ := security.NewToken()
	hash, err := security.HashPassword(random)
	if err != nil {
		return err
	}
	userID, err := s.createUser(ctx, r.Name, r.Email, hash, nil, r.Role, nil, c)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO partner_users(user_id, partner_id) VALUES ($1,$2)`, userID, partnerID); err != nil {
		return err
	}
	var partnerName string
	_ = s.DB.QueryRow(ctx, `SELECT name FROM partners WHERE id=$1`, partnerID).Scan(&partnerName)
	if err := s.sendInvite(ctx, userID, r.Email, r.Name, partnerName, "partner_invite"); err != nil {
		return err
	}
	s.audit(c, nil, "partner.user_created", "user", userID, map[string]any{"partner_id": partnerID, "role": r.Role})
	return c.Status(201).JSON(fiber.Map{"id": userID})
}

func (s *Server) partnerCreateUser(c *fiber.Ctx) error { return s.createPartnerUser(c, pid(c)) }

func (s *Server) partnerRemoveUser(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	p := mustPrincipal(c)
	if id == p.UserID {
		return apiErr(422, "validation", "você não pode remover o próprio acesso")
	}
	ctx := c.UserContext()
	tag, err := s.DB.Exec(ctx, `UPDATE users SET status='DISABLED', updated_at=now() WHERE id=$1
		AND id IN (SELECT user_id FROM partner_users WHERE partner_id=$2)`, id, pid(c))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	_, _ = s.DB.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, id)
	s.audit(c, nil, "partner.user_disabled", "user", id, nil)
	return c.SendStatus(204)
}
