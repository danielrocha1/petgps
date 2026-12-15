package api

import (
	"context"
	"errors"
	"fmt"
	"time"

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

// fullAccessSQL: condição de acesso completo do tutor $1 — assinatura ativa (AUTHORIZED, ou pausada só pelo mês grátis
// de indicação) ou o mês grátis da primeira tag em andamento.
const fullAccessSQL = `(EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1
	AND (status='AUTHORIZED' OR (status='PAUSED' AND credit_resume_at IS NOT NULL)))
	OR EXISTS(SELECT 1 FROM users WHERE id=$1 AND trial_ends_at > now()))`

// startFirstTagTrial dá 1 mês grátis (sem cartão) na primeira tag que o tutor ativa. Uma vez por conta: não vale para
// quem já ativou alguma tag ou já assinou. Chamar antes de registrar a ativação. Devolve o fim do mês, se concedido.
func startFirstTagTrial(ctx context.Context, tx pgx.Tx, ownerID string) (*time.Time, error) {
	var ends time.Time
	err := tx.QueryRow(ctx, `UPDATE users u SET trial_ends_at = now() + interval '1 month', updated_at=now()
		WHERE u.id=$1 AND u.role='CUSTOMER' AND u.trial_ends_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM tag_activations a WHERE a.owner_id=u.id AND a.action='ACTIVATED')
		  AND NOT EXISTS (SELECT 1 FROM subscriptions s WHERE s.user_id=u.id AND s.started_at IS NOT NULL)
		RETURNING u.trial_ends_at`, ownerID).Scan(&ends)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ends, nil
}

// hasFullAccess diz se o tutor tem assinatura ativa ou está no mês grátis (fullAccessSQL). Sem isso, o tutor cadastra e
// edita animais, ativa tags e marca perdido/encontrado, mas não vê leituras, mapa, contatos de
// emergência nem o histórico de notificações. A página pública e os alertas não dependem disso.
func (s *Server) hasFullAccess(ctx context.Context, userID string) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT `+fullAccessSQL, userID).Scan(&ok)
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
