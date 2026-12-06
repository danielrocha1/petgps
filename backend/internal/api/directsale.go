package api

// Venda direta: o administrador cadastra o tutor, o animal e ativa uma tag do estoque
// central (tags sem parceiro). O tutor recebe um convite por e-mail para definir a senha
// e passa a administrar tudo pelo próprio painel; a assinatura é paga por ele no Mercado Pago.

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"petgps/internal/security"
)

const directSaleSender = "A equipe PETGPS"

type newCustomerReq struct {
	Name            string  `json:"name"`
	Email           string  `json:"email"`
	Phone           *string `json:"phone"`
	ConsentDeclared bool    `json:"consent_declared"`
}

func (r *newCustomerReq) validate() error {
	v := newV()
	v.str("name", &r.Name, 2, 120)
	v.email("email", &r.Email)
	v.phone("phone", &r.Phone)
	if !r.ConsentDeclared {
		v.add("consent_declared", "confirme que o tutor autorizou o cadastro e recebeu os termos")
	}
	return v.err()
}

// directCustomer garante que o usuário é um tutor ativo da venda direta (sem parceiro de origem).
func (s *Server) directCustomer(c *fiber.Ctx, id string) error {
	var ok bool
	err := s.DB.QueryRow(c.UserContext(), `SELECT true FROM users WHERE id=$1 AND role='CUSTOMER' AND origin_partner_id IS NULL AND deleted_at IS NULL`, id).Scan(&ok)
	return notFoundIf(err)
}

func (s *Server) adminCreateCustomer(c *fiber.Ctx) error {
	var r newCustomerReq
	if err := bind(c, &r); err != nil {
		return err
	}
	if err := r.validate(); err != nil {
		return err
	}
	ctx := c.UserContext()
	random, _ := security.NewToken()
	hash, err := security.HashPassword(random)
	if err != nil {
		return err
	}
	userID, err := s.createUser(ctx, r.Name, r.Email, hash, r.Phone, "CUSTOMER", nil, c)
	if err != nil {
		return err
	}
	if err := s.sendInvite(ctx, userID, r.Email, r.Name, directSaleSender, "customer_invite"); err != nil {
		return err
	}
	s.audit(c, nil, "admin.customer_created", "user", userID, nil)
	return c.Status(201).JSON(fiber.Map{"id": userID})
}

func (s *Server) adminCustomers(c *fiber.Ctx) error {
	return s.listSaleCustomers(c, "u.origin_partner_id IS NULL")
}

func (s *Server) adminGetCustomer(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	if err := s.directCustomer(c, id); err != nil {
		return err
	}
	return s.customerSaleDetail(c, id)
}

func (s *Server) adminCreateCustomerPet(c *fiber.Ctx) error {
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
	if err := s.directCustomer(c, customerID); err != nil {
		return err
	}
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	petID, err := s.insertPet(ctx, tx, customerID, nil, in)
	if err != nil {
		return err
	}
	s.audit(c, tx, "admin.pet_created", "pet", petID, map[string]any{"customer_id": customerID})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": petID})
}

// adminActivateTag: ativa uma tag do ESTOQUE CENTRAL para um animal da venda direta.
// Tags enviadas a parceiros ficam com eles (são a base das comissões).
func (s *Server) adminActivateTag(c *fiber.Ctx) error {
	var r struct {
		Code  string `json:"code"`
		PetID string `json:"pet_id"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	if !uuidRe.MatchString(r.PetID) {
		return apiErr(422, "validation", "animal inválido")
	}
	ctx := c.UserContext()
	var ownerID string
	err := s.DB.QueryRow(ctx, `SELECT p.owner_id FROM pets p JOIN users u ON u.id=p.owner_id
		WHERE p.id=$1 AND p.deleted_at IS NULL AND u.role='CUSTOMER' AND u.origin_partner_id IS NULL AND u.deleted_at IS NULL`, r.PetID).Scan(&ownerID)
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
	if t.PartnerID != nil {
		return apiErr(422, "tag_partner_stock", "esta tag está no estoque de um parceiro; use uma tag do estoque central")
	}
	if !activatable(t.Status) {
		return errTagUnavailable
	}
	if err := s.activateTag(ctx, tx, t, r.PetID, ownerID, mustPrincipal(c).UserID, nil); err != nil {
		return err
	}
	s.audit(c, tx, "admin.tag_activated", "tag", t.ID, map[string]any{"pet_id": r.PetID})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": t.ID, "display_code": security.FormatPublicCode(t.Code)})
}

// resendCustomerInvite: novo link de definição de senha para quem ainda não acessou.
func (s *Server) resendCustomerInvite(c *fiber.Ctx, id, sender string) error {
	ctx := c.UserContext()
	var name, email string
	var verified bool
	if err := s.DB.QueryRow(ctx, `SELECT name, email, email_verified_at IS NOT NULL FROM users WHERE id=$1`, id).Scan(&name, &email, &verified); err != nil {
		return notFoundIf(err)
	}
	if verified {
		return apiErr(409, "already_active", "o tutor já acessou a conta; ele pode usar “Esqueci a senha” se precisar")
	}
	if err := s.sendInvite(ctx, id, email, name, sender, "customer_invite"); err != nil {
		return err
	}
	s.audit(c, nil, "customer.invite_resent", "user", id, nil)
	return c.SendStatus(204)
}

func (s *Server) adminResendInvite(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	if err := s.directCustomer(c, id); err != nil {
		return err
	}
	return s.resendCustomerInvite(c, id, directSaleSender)
}

func (s *Server) partnerResendInvite(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	partnerID := pid(c)
	if err := s.partnerCustomer(c.UserContext(), partnerID, id); err != nil {
		return err
	}
	var partnerName string
	_ = s.DB.QueryRow(c.UserContext(), `SELECT name FROM partners WHERE id=$1`, partnerID).Scan(&partnerName)
	return s.resendCustomerInvite(c, id, partnerName)
}

// customerSaleDetail: dados operacionais do tutor para quem vendeu (parceiro ou admin).
// Sem coordenadas e sem informações médicas privadas.
func (s *Server) customerSaleDetail(c *fiber.Ctx, id string) error {
	ctx := c.UserContext()
	users, err := s.queryList(ctx, `SELECT id, name, email, phone, created_at, email_verified_at IS NOT NULL AS email_verified FROM users WHERE id=$1`, id)
	if err != nil {
		return err
	}
	pets, err := s.queryList(ctx, `SELECT p.id, p.name, p.species, p.breed, p.status, p.created_at,
		(SELECT string_agg(t.public_code, ',') FROM nfc_tags t WHERE t.pet_id=p.id AND t.status='ACTIVE') AS active_codes
		FROM pets p WHERE p.owner_id=$1 AND p.deleted_at IS NULL ORDER BY p.created_at`, id)
	if err != nil {
		return err
	}
	subs, err := s.queryList(ctx, `SELECT s.status, sp.name AS plan_name, s.started_at, s.created_at FROM subscriptions s
		JOIN subscription_plans sp ON sp.id=s.plan_id WHERE s.user_id=$1 ORDER BY s.created_at DESC LIMIT 5`, id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"customer": users[0], "pets": pets, "subscriptions": subs})
}
