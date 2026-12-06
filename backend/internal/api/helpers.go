package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ---------------------------------------------------------------- Erros

type APIError struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

func apiErr(status int, code, msg string) *APIError {
	return &APIError{Status: status, Code: code, Message: msg}
}

var (
	errNotFound     = apiErr(404, "not_found", "recurso não encontrado")
	errUnauthorized = apiErr(401, "unauthorized", "faça login para continuar")
	errForbidden    = apiErr(403, "forbidden", "você não tem permissão para esta ação")
)

// notFoundIf converte pgx.ErrNoRows em 404.
func notFoundIf(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	return err
}

func isUniqueViolation(err error, constraint string) bool {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return constraint == "" || pe.ConstraintName == constraint
	}
	return false
}

// ---------------------------------------------------------------- Validação

type validator struct{ fields map[string]string }

func newV() *validator { return &validator{fields: map[string]string{}} }

func (v *validator) add(field, msg string) {
	if _, ok := v.fields[field]; !ok {
		v.fields[field] = msg
	}
}

func (v *validator) err() error {
	if len(v.fields) == 0 {
		return nil
	}
	return &APIError{Status: 422, Code: "validation", Message: "verifique os campos informados", Fields: v.fields}
}

// str normaliza e valida tamanho de texto livre.
func (v *validator) str(field string, s *string, min, max int) {
	*s = strings.TrimSpace(*s)
	n := utf8.RuneCountInString(*s)
	if n < min {
		if min == 1 {
			v.add(field, "obrigatório")
		} else {
			v.add(field, fmt.Sprintf("mínimo de %d caracteres", min))
		}
	} else if n > max {
		v.add(field, fmt.Sprintf("máximo de %d caracteres", max))
	}
	if strings.ContainsRune(*s, 0) {
		v.add(field, "caracteres inválidos")
	}
}

func (v *validator) optStr(field string, s **string, max int) {
	if *s == nil {
		return
	}
	t := strings.TrimSpace(**s)
	if t == "" {
		*s = nil
		return
	}
	if utf8.RuneCountInString(t) > max {
		v.add(field, fmt.Sprintf("máximo de %d caracteres", max))
	}
	*s = &t
}

func (v *validator) oneOf(field, val string, opts ...string) {
	for _, o := range opts {
		if val == o {
			return
		}
	}
	v.add(field, "valor inválido")
}

func (v *validator) email(field string, s *string) {
	*s = strings.ToLower(strings.TrimSpace(*s))
	a, err := mail.ParseAddress(*s)
	if err != nil || a.Address != *s || len(*s) > 254 || !strings.Contains(strings.SplitN(*s, "@", 2)[1], ".") {
		v.add(field, "e-mail inválido")
	}
}

var nonDigit = regexp.MustCompile(`\D`)

// phone normaliza para dígitos (formato E.164 sem "+"), assumindo Brasil (55) quando ausente.
func (v *validator) phone(field string, s **string) {
	if *s == nil || strings.TrimSpace(**s) == "" {
		*s = nil
		return
	}
	d := nonDigit.ReplaceAllString(**s, "")
	if len(d) == 10 || len(d) == 11 {
		d = "55" + d
	}
	if len(d) < 12 || len(d) > 15 {
		v.add(field, "telefone inválido (use DDD + número)")
		return
	}
	*s = &d
}

func (v *validator) date(field string, s **string) *time.Time {
	if *s == nil || **s == "" {
		*s = nil
		return nil
	}
	t, err := time.Parse("2006-01-02", **s)
	if err != nil || t.After(time.Now()) || t.Year() < 1980 {
		v.add(field, "data inválida")
		return nil
	}
	return &t
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// paramUUID lê um parâmetro de rota UUID; inválido vira 404 (não revela formato interno).
func paramUUID(c *fiber.Ctx, name string) (string, error) {
	id := c.Params(name)
	if !uuidRe.MatchString(id) {
		return "", errNotFound
	}
	return strings.ToLower(id), nil
}

func bind(c *fiber.Ctx, out any) error {
	if !strings.HasPrefix(c.Get("Content-Type"), "application/json") {
		return apiErr(415, "unsupported_media_type", "envie JSON")
	}
	dec := json.NewDecoder(strings.NewReader(string(c.Body())))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return apiErr(400, "bad_json", "JSON inválido: "+err.Error())
	}
	return nil
}

// ---------------------------------------------------------------- Paginação

type page struct {
	Limit  int
	Offset int
	Q      string
}

func pageOf(c *fiber.Ctx) page {
	limit, _ := strconv.Atoi(c.Query("limit", "25"))
	if limit <= 0 || limit > 200 {
		limit = 25
	}
	p, _ := strconv.Atoi(c.Query("page", "1"))
	if p < 1 {
		p = 1
	}
	q := strings.TrimSpace(c.Query("q"))
	if len(q) > 100 {
		q = q[:100]
	}
	return page{Limit: limit, Offset: (p - 1) * limit, Q: q}
}

func likeQ(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// collect lê todas as linhas como mapas (nomes das colunas → valores) para listagens.
func collect(rows pgx.Rows) ([]map[string]any, error) {
	defer rows.Close()
	out := []map[string]any{}
	fields := rows.FieldDescriptions()
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		m := make(map[string]any, len(vals))
		for i, f := range fields {
			v := vals[i]
			// UUIDs chegam como [16]byte
			if b, ok := v.([16]byte); ok {
				v = fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
			}
			m[string(f.Name)] = v
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Server) queryList(ctx context.Context, sql string, args ...any) ([]map[string]any, error) {
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return collect(rows)
}

func listResponse(c *fiber.Ctx, items []map[string]any, total int64, p page) error {
	return c.JSON(fiber.Map{"items": items, "total": total, "limit": p.Limit, "offset": p.Offset})
}

// ---------------------------------------------------------------- Auditoria

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (s *Server) audit(c *fiber.Ctx, db execer, action, entityType, entityID string, meta map[string]any) {
	p := principalOf(c)
	var actor, role, partner *string
	if p != nil {
		actor, role, partner = &p.UserID, &p.Role, p.PartnerID
	}
	if meta == nil {
		meta = map[string]any{}
	}
	mb, _ := json.Marshal(meta)
	if db == nil {
		db = s.DB
	}
	if _, err := db.Exec(c.UserContext(), `INSERT INTO audit_logs(actor_user_id, actor_role, partner_id, action, entity_type, entity_id, ip_hash, metadata)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, actor, role, partner, action, entityType, entityID, s.Signer.HashIP(c.IP()), mb); err != nil {
		s.Log.Error("falha ao gravar auditoria", "action", action, "err", err)
	}
}

func brl(cents int) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	s := fmt.Sprintf("R$ %d,%02d", cents/100, cents%100)
	if neg {
		s = "-" + s
	}
	return s
}

var brTZ = func() *time.Location {
	l, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return time.FixedZone("BRT", -3*3600)
	}
	return l
}()

func fmtWhen(t time.Time) string { return t.In(brTZ).Format("02/01/2006 15:04") + " (horário de Brasília)" }
