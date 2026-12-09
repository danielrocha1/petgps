package api

// Venda direta: o administrador cadastra o tutor, o animal e ativa uma tag do estoque
// central (tags sem parceiro). O tutor recebe um convite por e-mail para definir a senha
// e passa a administrar tudo pelo próprio painel; a assinatura é paga por ele no Mercado Pago.

import (
	"errors"
	"strings"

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
	err := s.DB.QueryRow(c.UserContext(), `SELECT true FROM users WHERE id=$1 AND role='CUSTOMER' AND (origin_partner_id IS NULL OR sold_directly) AND deleted_at IS NULL`, id).Scan(&ok)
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
	if _, err := s.DB.Exec(ctx, `UPDATE users SET sold_directly=true WHERE id=$1`, userID); err != nil {
		return err
	}
	if err := s.sendInvite(ctx, userID, r.Email, r.Name, directSaleSender, "customer_invite"); err != nil {
		return err
	}
	s.audit(c, nil, "admin.customer_created", "user", userID, nil)
	return c.Status(201).JSON(fiber.Map{"id": userID})
}

func (s *Server) adminCustomers(c *fiber.Ctx) error {
	return s.listSaleCustomers(c, "(u.origin_partner_id IS NULL OR u.sold_directly)")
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
	if err := checkPetLimit(ctx, tx, customerID); err != nil {
		return err
	}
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
		WHERE p.id=$1 AND p.deleted_at IS NULL AND u.role='CUSTOMER' AND (u.origin_partner_id IS NULL OR u.sold_directly) AND u.deleted_at IS NULL`, r.PetID).Scan(&ownerID)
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
	users, err := s.queryList(ctx, `SELECT id, name, email, phone, created_at, email_verified_at IS NOT NULL AS email_verified,
		EXISTS (SELECT 1 FROM sessions WHERE user_id=users.id) AS has_logged_in FROM users WHERE id=$1`, id)
	if err != nil {
		return err
	}
	pets, err := s.queryList(ctx, `SELECT p.id, p.name, p.species, p.breed, p.status, p.photo_key, p.created_at,
		(SELECT string_agg(t.public_code, ',') FROM nfc_tags t WHERE t.pet_id=p.id AND t.status='ACTIVE') AS active_codes
		FROM pets p WHERE p.owner_id=$1 AND p.deleted_at IS NULL ORDER BY p.created_at`, id)
	if err != nil {
		return err
	}
	s.attachPhotos(pets, "photo_key", "photo_url")
	subs, err := s.queryList(ctx, `SELECT s.status, sp.name AS plan_name, s.started_at, s.created_at FROM subscriptions s
		JOIN subscription_plans sp ON sp.id=s.plan_id WHERE s.user_id=$1 ORDER BY s.created_at DESC LIMIT 5`, id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"customer": users[0], "pets": pets, "subscriptions": subs})
}

// prefixFields renomeia os campos de um erro de validação (ex.: "name" → "pet.name"),
// para o assistente saber em qual etapa está o problema.
func prefixFields(err error, prefix string) error {
	var ae *APIError
	if !errors.As(err, &ae) || ae.Fields == nil {
		return err
	}
	f := make(map[string]string, len(ae.Fields))
	for k, v := range ae.Fields {
		f[prefix+k] = v
	}
	return &APIError{Status: ae.Status, Code: ae.Code, Message: ae.Message, Fields: f}
}

// adminCreateSale: venda direta completa numa única transação, na ordem do balcão:
// animal → tutor → (tag) → acesso. O acesso é por convite (o tutor cria a senha pelo
// e-mail) ou com a senha definida na hora, junto com o tutor. A senha nunca vai por e-mail.
func (s *Server) adminCreateSale(c *fiber.Ctx) error { return s.createSale(c, nil, directSaleSender) }

// partnerCreateSale: a mesma venda feita pela clínica, com tag do estoque dela;
// o tutor fica vinculado ao parceiro (comissões e isolamento de dados).
func (s *Server) partnerCreateSale(c *fiber.Ctx) error {
	partnerID := pid(c)
	var name string
	if err := s.DB.QueryRow(c.UserContext(), `SELECT name FROM partners WHERE id=$1`, partnerID).Scan(&name); err != nil {
		return err
	}
	return s.createSale(c, &partnerID, name)
}

func (s *Server) createSale(c *fiber.Ctx, partnerID *string, sender string) error {
	var r struct {
		Pet      petIn          `json:"pet"`
		Customer newCustomerReq `json:"customer"`
		TagCode  string         `json:"tag_code"`
		Access   string         `json:"access"` // INVITE | PASSWORD
		Password string         `json:"password"`
		// só na venda direta (admin): clínica de origem e cupons para a assinatura
		ClinicID    string   `json:"clinic_id"`
		CouponCodes []string `json:"coupon_codes"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	if err := r.Pet.validate(); err != nil {
		return prefixFields(err, "pet.")
	}
	if err := r.Customer.validate(); err != nil {
		return prefixFields(err, "customer.")
	}
	v := newV()
	v.oneOf("access", r.Access, "INVITE", "PASSWORD")
	if r.Access == "PASSWORD" {
		if err := security.ValidatePassword(r.Password); err != nil {
			v.add("password", err.Error())
		}
	}
	if partnerID != nil && (r.ClinicID != "" || len(r.CouponCodes) > 0) {
		v.add("clinic_id", "a clínica não escolhe clínica de origem nem cupons")
	}
	if r.ClinicID != "" && !uuidRe.MatchString(r.ClinicID) {
		v.add("clinic_id", "clínica inválida")
	}
	if len(r.CouponCodes) > 5 {
		v.add("coupon_codes", "no máximo 5 cupons")
	}
	if err := v.err(); err != nil {
		return err
	}

	ctx := c.UserContext()
	pw := r.Password
	if r.Access == "INVITE" {
		pw, _ = security.NewToken() // senha aleatória e desconhecida até o tutor usar o convite
	}
	hash, err := security.HashPassword(pw)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	origin := partnerID
	if partnerID == nil && r.ClinicID != "" {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT true FROM partners WHERE id=$1 AND status='ACTIVE' AND deleted_at IS NULL`, r.ClinicID).Scan(&ok); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return &APIError{Status: 422, Code: "validation", Message: "clínica não encontrada ou inativa", Fields: map[string]string{"clinic_id": "clínica inválida"}}
			}
			return err
		}
		origin = &r.ClinicID
	}
	userID, err := s.createUserTx(ctx, tx, r.Customer.Name, r.Customer.Email, hash, r.Customer.Phone, "CUSTOMER", origin, c)
	if err != nil {
		return prefixFields(err, "customer.")
	}
	if partnerID == nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET sold_directly=true WHERE id=$1`, userID); err != nil {
			return err
		}
	}
	coupons := 0
	seen := map[string]bool{}
	for _, raw := range r.CouponCodes {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		tag, err := tx.Exec(ctx, `INSERT INTO customer_coupons(user_id, coupon_id, assigned_by)
			SELECT $1, c.id, $3 FROM coupons c WHERE c.code=$2 AND c.active AND (c.valid_until IS NULL OR c.valid_until > now())`, userID, code, mustPrincipal(c).UserID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return &APIError{Status: 422, Code: "coupon_invalid", Message: "cupom " + code + " inválido ou expirado", Fields: map[string]string{"coupon_codes": "cupom " + code + " inválido ou expirado"}}
		}
		coupons++
	}
	petID, err := s.insertPet(ctx, tx, userID, partnerID, r.Pet)
	if err != nil {
		return err
	}
	var display string
	if strings.TrimSpace(r.TagCode) != "" {
		t, err := s.lockTagByCode(ctx, tx, r.TagCode)
		if err != nil {
			return tagFieldErr(err)
		}
		switch {
		case partnerID == nil && t.PartnerID != nil:
			return &APIError{Status: 422, Code: "tag_partner_stock", Message: "esta tag está no estoque de um parceiro; use uma tag do estoque central",
				Fields: map[string]string{"tag_code": "tag do estoque de um parceiro"}}
		case partnerID != nil && (t.PartnerID == nil || *t.PartnerID != *partnerID):
			return tagFieldErr(errTagUnavailable) // tag de outro estoque: não revela de quem é
		}
		if !activatable(t.Status) {
			return tagFieldErr(errTagUnavailable)
		}
		if err := s.activateTag(ctx, tx, t, petID, userID, mustPrincipal(c).UserID, partnerID); err != nil {
			return err
		}
		display = security.FormatPublicCode(t.Code)
	}
	if r.Access == "INVITE" {
		err = s.sendInviteTx(ctx, tx, userID, r.Customer.Email, r.Customer.Name, sender, "customer_invite")
	} else {
		err = s.sendVerificationTx(ctx, tx, userID, r.Customer.Email, r.Customer.Name)
	}
	if err != nil {
		return err
	}
	action := "admin.sale_created"
	if partnerID != nil {
		action = "partner.sale_created"
	}
	s.audit(c, tx, action, "user", userID, map[string]any{"pet_id": petID, "access": r.Access, "tag": display != "", "clinic_id": r.ClinicID, "coupons": coupons})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"customer_id": userID, "pet_id": petID, "tag_display_code": display})
}

func tagFieldErr(err error) error {
	var ae *APIError
	if errors.As(err, &ae) {
		return &APIError{Status: ae.Status, Code: ae.Code, Message: "código de tag inválido ou tag indisponível",
			Fields: map[string]string{"tag_code": "tag não encontrada ou já usada"}}
	}
	return err
}

// adminDeleteCustomer exclui (anonimiza) a conta de um cliente: cancela cobranças no Mercado Pago,
// apaga dados pessoais e fotos e remove os cupons vinculados na venda. Pagamentos ficam por obrigação fiscal.
func (s *Server) adminDeleteCustomer(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	var role string
	if err := s.DB.QueryRow(ctx, `SELECT role FROM users WHERE id=$1 AND deleted_at IS NULL`, id).Scan(&role); err != nil {
		return notFoundIf(err)
	}
	if role != "CUSTOMER" {
		return apiErr(422, "validation", "só contas de cliente podem ser excluídas aqui")
	}
	if err := s.cancelLiveSubscriptions(ctx, id, "conta excluída pelo administrador"); err != nil {
		return apiErr(502, "billing_error", "não foi possível cancelar a assinatura no Mercado Pago agora; tente novamente em instantes")
	}
	if _, err := s.DB.Exec(ctx, `DELETE FROM customer_coupons WHERE user_id=$1`, id); err != nil {
		return err
	}
	keys, err := s.anonymizeUser(ctx, id)
	if err != nil {
		return err
	}
	for _, k := range keys {
		if err := s.Store.Delete(ctx, k); err != nil {
			s.Log.Warn("falha ao remover foto na exclusão de conta", "key", k, "err", err)
		}
	}
	s.audit(c, nil, "admin.customer_deleted", "user", id, nil)
	return c.JSON(fiber.Map{"deleted": true})
}
