package api

import (
	"context"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
)

// PetLimit é o máximo de animais por conta de tutor (com ou sem assinatura).
const PetLimit = 5

// checkPetLimit trava a linha do tutor (evita duas criações simultâneas passarem do limite)
// e recusa um novo animal quando a conta já tem PetLimit.
func checkPetLimit(ctx context.Context, tx pgx.Tx, ownerID string) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id=$1 FOR UPDATE`, ownerID); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM pets WHERE owner_id=$1 AND deleted_at IS NULL`, ownerID).Scan(&count); err != nil {
		return err
	}
	if count >= PetLimit {
		return apiErr(422, "pet_limit", fmt.Sprintf("cada conta pode ter até %d animais", PetLimit))
	}
	return nil
}

// hasFullAccess diz se o tutor tem assinatura ativa (AUTHORIZED, ou pausada só pelo mês grátis de indicação). Sem ela, o tutor cadastra e
// edita animais, ativa tags e marca perdido/encontrado, mas não vê leituras, mapa, contatos de
// emergência nem o histórico de notificações. A página pública e os alertas não dependem disso.
func (s *Server) hasFullAccess(ctx context.Context, userID string) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1
		AND (status='AUTHORIZED' OR (status='PAUSED' AND credit_resume_at IS NOT NULL)))`, userID).Scan(&ok)
	return ok, err
}

var errSubscriptionRequired = apiErr(402, "subscription_required", "esta função faz parte da assinatura PETGPS")

// requireSubscription bloqueia rotas do tutor que exigem assinatura ativa.
func (s *Server) requireSubscription(c *fiber.Ctx) error {
	ok, err := s.hasFullAccess(c.UserContext(), mustPrincipal(c).UserID)
	if err != nil {
		return err
	}
	if !ok {
		return errSubscriptionRequired
	}
	return c.Next()
}
