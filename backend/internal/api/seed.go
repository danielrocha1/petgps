package api

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"petgps/internal/security"
)

// DemoPassword é a senha das contas fictícias criadas por seed-demo (somente desenvolvimento).
const DemoPassword = "petgps-demo-2026"

// CreateAdmin cria (ou promove) um SUPER_ADMIN.
func (s *Server) CreateAdmin(ctx context.Context, email, name, password string) error {
	if err := security.ValidatePassword(password); err != nil {
		return fmt.Errorf("PETGPS_ADMIN_PASSWORD: %w", err)
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return err
	}
	email = strings.ToLower(strings.TrimSpace(email))
	_, err = s.DB.Exec(ctx, `INSERT INTO users(email, name, password_hash, role, email_verified_at, terms_accepted_at)
		VALUES ($1,$2,$3,'SUPER_ADMIN',now(),now())
		ON CONFLICT (email) DO UPDATE SET role='SUPER_ADMIN', password_hash=EXCLUDED.password_hash, status='ACTIVE'`, email, name, hash)
	if err == nil {
		_, err = s.DB.Exec(ctx, `INSERT INTO notification_preferences(user_id) SELECT id FROM users WHERE email=$1 ON CONFLICT DO NOTHING`, email)
	}
	return err
}

// SeedDemo cria dados fictícios (sem pessoas reais) para demonstração e testes manuais.
func (s *Server) SeedDemo(ctx context.Context) error {
	var exists bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email='admin@demo.petgps.test')`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return errors.New("dados de demonstração já existem")
	}
	hash, err := security.HashPassword(DemoPassword)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	mkUser := func(email, name, role string, partner *string) (string, error) {
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO users(email, name, password_hash, role, email_verified_at, terms_accepted_at, terms_version, origin_partner_id)
			VALUES ($1,$2,$3,$4,now(),now(),'demo',$5) RETURNING id`, email, name, hash, role, partner).Scan(&id)
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO notification_preferences(user_id) VALUES ($1)`, id)
		}
		return id, err
	}
	if _, err := mkUser("admin@demo.petgps.test", "Administrador Demo", "SUPER_ADMIN", nil); err != nil {
		return err
	}
	var partnerID string
	if err := tx.QueryRow(ctx, `INSERT INTO partners(name, kind, email, city, state, referral_code, commission_setup_percent, commission_recurring_percent, commission_recurring_months)
		VALUES ('Clínica Veterinária Exemplo','CLINIC','clinica@demo.petgps.test','Cidade Exemplo','SP','DEMO2026',30,10,12) RETURNING id`).Scan(&partnerID); err != nil {
		return err
	}
	staff, err := mkUser("clinica@demo.petgps.test", "Equipe Clínica Exemplo", "PARTNER_ADMIN", nil)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO partner_users(user_id, partner_id) VALUES ($1,$2)`, staff, partnerID); err != nil {
		return err
	}
	tutor, err := mkUser("tutor@demo.petgps.test", "Tutor Demonstração", "CUSTOMER", &partnerID)
	if err != nil {
		return err
	}
	phone := "5511900000000"
	petID, err := s.insertPet(ctx, tx, tutor, &partnerID, petIn{Name: "Thor", Species: "DOG", Sex: "MALE", Profile: petProfileIn{
		PhysicalTraits: "Porte médio, pelagem caramelo, coleira azul.", Behavior: "Dócil, mas assustado com barulho.",
		MedicalInfo: "Alérgico a frango.", MedicalInfoPublic: true, MedicalCritical: true,
		PublicMessage: "Estou perdido? Minha família quer me encontrar!", ContactPhone: &phone, ShowWhatsApp: true}})
	if err != nil {
		return err
	}
	var batchID string
	if err := tx.QueryRow(ctx, `INSERT INTO tag_batches(label, quantity, partner_id) VALUES ('Lote demonstração', 10, $1) RETURNING id`, partnerID).Scan(&batchID); err != nil {
		return err
	}
	tags, err := s.createTags(ctx, tx, 10, batchID, &partnerID, nil, nil, nil)
	if err != nil {
		return err
	}
	t := &tagRow{ID: tags[0].ID, Code: tags[0].Code, PartnerID: &partnerID}
	if err := s.activateTag(ctx, tx, t, petID, tutor, staff, &partnerID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Println("Dados de demonstração criados (senha de todas as contas: " + DemoPassword + ")")
	fmt.Println("  admin@demo.petgps.test   — SUPER_ADMIN")
	fmt.Println("  clinica@demo.petgps.test — PARTNER_ADMIN (código de indicação DEMO2026)")
	fmt.Println("  tutor@demo.petgps.test   — CUSTOMER (pet Thor)")
	fmt.Println("  Tag ativa:  " + s.tagURL(tags[0].Code, "nfc"))
	fmt.Printf("  Tag livre:  código %s  PIN %s\n", security.FormatPublicCode(tags[1].Code), tags[1].PIN)
	return nil
}
