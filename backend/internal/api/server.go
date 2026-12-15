// Package api expõe a API HTTP do PETGPS (Fiber).
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"
	"github.com/jackc/pgx/v5/pgxpool"

	"petgps/internal/config"
	"petgps/internal/mercadopago"
	"petgps/internal/security"
	"petgps/internal/storage"
)

type Server struct {
	Cfg     *config.Config
	DB      *pgxpool.Pool
	Log     *slog.Logger
	MP      *mercadopago.Client
	Store   storage.Storage
	Signer  *security.Signer
	App     *fiber.App
	Now     func() time.Time
	perms   map[string]map[string]bool // role → permissões (carregado do banco)
}

func New(cfg *config.Config, pool *pgxpool.Pool, log *slog.Logger, mp *mercadopago.Client, store storage.Storage) (*Server, error) {
	s := &Server{Cfg: cfg, DB: pool, Log: log, MP: mp, Store: store, Signer: security.NewSigner(cfg.SecretKey), Now: time.Now}
	if err := s.loadPermissions(context.Background()); err != nil {
		return nil, err
	}
	fc := fiber.Config{
		AppName:               "petgps",
		BodyLimit:             6 * 1024 * 1024,
		ReadTimeout:           20 * time.Second,
		WriteTimeout:          30 * time.Second,
		IdleTimeout:           60 * time.Second,
		ErrorHandler:          s.errorHandler,
		DisableStartupMessage: true,
	}
	if cfg.TrustProxy {
		fc.ProxyHeader = "X-Real-IP" // definido pelo Nginx
	}
	s.App = fiber.New(fc)
	s.routes()
	return s, nil
}

func (s *Server) loadPermissions(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `SELECT role_code, permission_code FROM role_permissions`)
	if err != nil {
		return err
	}
	defer rows.Close()
	s.perms = map[string]map[string]bool{}
	for rows.Next() {
		var r, p string
		if err := rows.Scan(&r, &p); err != nil {
			return err
		}
		if s.perms[r] == nil {
			s.perms[r] = map[string]bool{}
		}
		s.perms[r][p] = true
	}
	return rows.Err()
}

func (s *Server) routes() {
	app := s.App
	app.Use(recover.New())
	app.Use(requestid.New())
	app.Use(securityHeaders)
	app.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Join(s.Cfg.AllowedOrigins, ","),
		AllowCredentials: true,
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE",
		AllowHeaders:     "Content-Type",
		MaxAge:           600,
	}))
	app.Use(s.csrfGuard)

	healthz := func(c *fiber.Ctx) error { return c.JSON(fiber.Map{"status": "ok"}) }
	app.Get("/healthz", healthz)
	app.Get("/api/healthz", healthz) // também pelo proxy do frontend (/api/*), usado pelo keep-alive
	app.Get("/readyz", func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()
		if err := s.DB.Ping(ctx); err != nil {
			return c.Status(503).JSON(fiber.Map{"status": "db_unavailable"})
		}
		return c.JSON(fiber.Map{"status": "ready"})
	})
	if l, ok := s.Store.(*storage.Local); ok {
		app.Static("/media", l.Dir, fiber.Static{MaxAge: 86400})
	}

	api := app.Group("/api", s.limit(300, time.Minute, "global"))

	// ---------------- Público (sem login)
	pub := api.Group("/public")
	pub.Get("/tags/:code", s.limit(40, time.Minute, "pubtag"), s.publicTag)
	pub.Post("/scans/:id/location", s.limit(12, time.Minute, "publoc"), s.publicLocation)
	pub.Post("/scans/:id/location-status", s.limit(20, time.Minute, "pubstatus"), s.publicLocationStatus)
	pub.Get("/scans/:id/contact", s.limit(20, time.Minute, "pubcontact"), s.publicContact)
	pub.Get("/plans", s.listActivePlans)
	pub.Post("/reminders/stop", s.limit(20, time.Minute, "pubstop"), s.stopReminders)
	pub.Get("/partners/:ref", s.limit(30, time.Minute, "pubref"), s.publicPartnerByRef)

	api.Post("/webhooks/mercadopago", s.limit(600, time.Minute, "mpwh"), s.mpWebhook)

	// ---------------- Autenticação
	authLim := s.limit(10, time.Minute, "auth")
	au := api.Group("/auth")
	au.Post("/register", authLim, s.register)
	au.Post("/login", authLim, s.login)
	au.Post("/logout", s.logout)
	au.Post("/verify-email", authLim, s.verifyEmail)
	au.Post("/forgot-password", authLim, s.forgotPassword)
	au.Post("/reset-password", authLim, s.resetPassword)

	// ---------------- Conta (qualquer usuário logado)
	me := api.Group("/me", s.requireAuth)
	me.Get("/", s.me)
	me.Patch("/", s.updateMe)
	me.Post("/password", s.changePassword)
	me.Post("/resend-verification", authLim, s.resendVerification)
	me.Get("/sessions", s.listSessions)
	me.Delete("/sessions/:id", s.revokeSession)
	me.Post("/sessions/revoke-others", s.revokeOtherSessions)
	me.Get("/notification-preferences", s.getNotifPrefs)
	me.Put("/notification-preferences", s.putNotifPrefs)
	me.Get("/notifications", s.myNotifications)
	me.Post("/notifications/seen", s.markNotificationsSeen)
	me.Get("/push", s.pushStatus)
	me.Post("/push/subscriptions", s.limit(20, time.Minute, "pushsub"), s.subscribePush)
	me.Delete("/push/subscriptions", s.unsubscribePush)
	me.Post("/push/test", s.limit(5, time.Minute, "pushtest"), s.testPush)
	me.Get("/export", s.exportMyData)
	me.Post("/delete-account", s.deleteMyAccount)

	// ---------------- Tutor
	cu := api.Group("/customer", s.requireAuth, s.requirePerm("customer.self"))
	cu.Get("/overview", s.customerOverview)
	cu.Get("/pets", s.listMyPets)
	cu.Post("/pets", s.createMyPet)
	cu.Get("/pets/:id", s.getMyPet)
	cu.Put("/pets/:id", s.updateMyPet)
	cu.Post("/pets/:id/photo", s.uploadPetPhoto)
	cu.Post("/pets/:id/status", s.setPetStatus)
	cu.Delete("/pets/:id", s.deleteMyPet)
	// Carteira de saúde e galeria (todos os tutores)
	cu.Get("/pets/:id/health", s.getPetHealth)
	cu.Put("/pets/:id/health", s.putPetHealth)
	cu.Post("/pets/:id/health/records", s.createHealthRecord)
	cu.Put("/pets/:id/health/records/:rid", s.updateHealthRecord)
	cu.Delete("/pets/:id/health/records/:rid", s.deleteHealthRecord)
	cu.Get("/health/upcoming", s.healthUpcoming)
	cu.Post("/pets/:id/photos", s.limit(30, time.Minute, "petphoto"), s.addPetPhoto)
	cu.Delete("/pets/:id/photos/:photoId", s.deletePetPhoto)
	cu.Post("/pets/:id/photos/:photoId/main", s.setMainPetPhoto)
	// Contatos de emergência, leituras e mapa exigem assinatura ativa.
	cu.Get("/contacts", s.requireSubscription, s.listContacts)
	cu.Post("/contacts", s.requireSubscription, s.createContact)
	cu.Put("/contacts/:id", s.requireSubscription, s.updateContact)
	cu.Delete("/contacts/:id", s.requireSubscription, s.deleteContact)
	cu.Get("/tags", s.listMyTags)
	cu.Get("/tags/check", s.limit(30, time.Minute, "tagcheck"), s.checkTagForActivation)
	cu.Post("/tags/activate", s.limit(10, time.Minute, "activate"), s.activateMyTag)
	cu.Post("/tags/:id/block", s.blockMyTag)
	cu.Post("/tags/:id/unblock", s.unblockMyTag)
	cu.Post("/tags/:id/replace", s.limit(10, time.Minute, "activate"), s.replaceMyTag)
	cu.Get("/scans", s.requireSubscription, s.listMyScans)
	cu.Get("/locations", s.requireSubscription, s.listMyLocations)
	cu.Get("/subscription", s.mySubscription)
	cu.Post("/subscription", s.subscribe)
	cu.Post("/subscription/cancel", s.cancelMySubscription)
	cu.Post("/subscription/pause", s.pauseMySubscription)
	cu.Post("/subscription/reactivate", s.reactivateMySubscription)
	cu.Post("/subscription/refresh", s.refreshMySubscription)
	cu.Get("/payments", s.myPayments)
	cu.Get("/coupons/check", s.limit(30, time.Minute, "coupon"), s.checkCoupon)
	cu.Get("/referral", s.myReferral)

	// ---------------- Parceiro (tenant isolado por partner_users)
	pa := api.Group("/partner", s.requireAuth, s.requirePartner)
	pa.Get("/dashboard", s.requirePerm("partner.dashboard"), s.partnerDashboard)
	pa.Get("/customers", s.requirePerm("partner.customers"), s.partnerCustomers)
	pa.Post("/customers", s.requirePerm("partner.customers"), s.partnerCreateCustomer)
	pa.Post("/sales", s.requirePerm("partner.customers"), s.requirePerm("partner.tags"), s.partnerCreateSale)
	pa.Get("/customers/:id", s.requirePerm("partner.customers"), s.partnerGetCustomer)
	pa.Post("/customers/:id/pets", s.requirePerm("partner.customers"), s.partnerCreatePet)
	pa.Post("/customers/:id/invite", s.requirePerm("partner.customers"), s.partnerResendInvite)
	pa.Get("/tags", s.requirePerm("partner.tags"), s.partnerTags)
	pa.Post("/pets/:id/photo", s.requirePerm("partner.customers"), s.staffUploadPetPhoto(true))
	pa.Get("/tags/check", s.requirePerm("partner.tags"), s.staffCheckTag(true))
	pa.Post("/tags/activate", s.requirePerm("partner.tags"), s.partnerActivateTag)
	pa.Get("/sales", s.requirePerm("partner.sales"), s.partnerSales)
	pa.Get("/commissions", s.requirePerm("partner.sales"), s.partnerCommissions)
	pa.Get("/payouts", s.requirePerm("partner.sales"), s.partnerPayouts)
	pa.Get("/payouts/:id", s.requirePerm("partner.sales"), s.partnerGetPayout)
	pa.Get("/payouts/:id/statement.csv", s.requirePerm("partner.sales"), s.partnerPayoutStatement)
	pa.Get("/payouts/:id/receipt", s.requirePerm("partner.sales"), s.partnerPayoutReceipt)
	pa.Get("/funnel", s.requirePerm("partner.dashboard"), s.partnerFunnel)
	pa.Get("/users", s.requirePerm("partner.users"), s.partnerUsers)
	pa.Post("/users", s.requirePerm("partner.users"), s.partnerCreateUser)
	pa.Delete("/users/:id", s.requirePerm("partner.users"), s.partnerRemoveUser)

	// ---------------- Administração
	ad := api.Group("/admin", s.requireAuth)
	ad.Get("/dashboard", s.requirePerm("admin.dashboard"), s.adminDashboard)
	ad.Get("/users", s.requirePerm("admin.users"), s.adminUsers)
	ad.Patch("/users/:id", s.requirePerm("admin.users"), s.adminUpdateUser)
	// venda direta (estoque central)
	ad.Get("/customers", s.requirePerm("admin.users"), s.adminCustomers)
	ad.Post("/customers", s.requirePerm("admin.users"), s.adminCreateCustomer)
	ad.Post("/sales", s.requirePerm("admin.users"), s.requirePerm("admin.tags"), s.adminCreateSale)
	ad.Get("/customers/:id", s.requirePerm("admin.users"), s.adminGetCustomer)
	ad.Post("/customers/:id/pets", s.requirePerm("admin.users"), s.adminCreateCustomerPet)
	ad.Post("/customers/:id/invite", s.requirePerm("admin.users"), s.adminResendInvite)
	ad.Delete("/customers/:id", s.requirePerm("admin.users"), s.adminDeleteCustomer)
	ad.Post("/pets/:id/photo", s.requirePerm("admin.users"), s.staffUploadPetPhoto(false))
	ad.Get("/tags/check", s.requirePerm("admin.tags"), s.staffCheckTag(false))
	ad.Post("/tags/activate", s.requirePerm("admin.tags"), s.adminActivateTag)
	ad.Get("/pets", s.requirePerm("admin.pets"), s.adminPets)
	ad.Get("/tags", s.requirePerm("admin.tags"), s.adminTags)
	ad.Post("/tags/batch", s.requirePerm("admin.tags"), s.adminCreateBatch)
	ad.Post("/tags/import", s.requirePerm("admin.tags"), s.adminImportTags)
	ad.Post("/tags/assign", s.requirePerm("admin.tags"), s.adminAssignTags)
	ad.Post("/tags/:id/status", s.requirePerm("admin.tags"), s.adminSetTagStatus)
	ad.Get("/tags/:id/qr.png", s.requirePerm("admin.tags"), s.adminTagQR)
	ad.Get("/batches", s.requirePerm("admin.tags"), s.adminBatches)
	ad.Get("/batches/:id/labels.csv", s.requirePerm("admin.tags"), s.adminBatchLabels)
	ad.Get("/batches/:id/qrcodes.zip", s.requirePerm("admin.tags"), s.adminBatchQRCodes)
	ad.Get("/scans", s.requirePerm("admin.scans"), s.adminScans)
	ad.Get("/scans/heatmap", s.requirePerm("admin.scans"), s.adminScanGrid)
	ad.Get("/plans", s.requirePerm("admin.plans"), s.adminPlans)
	ad.Post("/plans", s.requirePerm("admin.plans"), s.adminCreatePlan)
	ad.Put("/plans/:id", s.requirePerm("admin.plans"), s.adminUpdatePlan)
	ad.Post("/plans/:id/sync", s.requirePerm("admin.plans"), s.adminSyncPlan)
	ad.Get("/subscriptions", s.requirePerm("admin.subscriptions"), s.adminSubscriptions)
	ad.Post("/subscriptions/:id/refresh", s.requirePerm("admin.subscriptions"), s.adminRefreshSubscription)
	ad.Get("/payments", s.requirePerm("admin.finance"), s.adminPayments)
	ad.Get("/payment-events", s.requirePerm("admin.finance"), s.adminPaymentEvents)
	ad.Get("/partners", s.requirePerm("admin.partners"), s.adminPartners)
	ad.Post("/partners", s.requirePerm("admin.partners"), s.adminCreatePartner)
	ad.Put("/partners/:id", s.requirePerm("admin.partners"), s.adminUpdatePartner)
	ad.Post("/partners/:id/users", s.requirePerm("admin.partners"), s.adminCreatePartnerUser)
	ad.Get("/commissions", s.requirePerm("admin.partners"), s.adminCommissions)
	ad.Post("/commissions/:id/status", s.requirePerm("admin.partners"), s.adminSetCommissionStatus)
	ad.Get("/payouts", s.requirePerm("admin.partners"), s.adminPayouts)
	ad.Post("/payouts/close", s.requirePerm("admin.partners"), s.adminClosePeriod)
	ad.Get("/payouts/:id", s.requirePerm("admin.partners"), s.adminGetPayout)
	ad.Post("/payouts/:id/pay", s.requirePerm("admin.partners"), s.adminPayPayout)
	ad.Post("/payouts/:id/cancel", s.requirePerm("admin.partners"), s.adminCancelPayout)
	ad.Get("/payouts/:id/statement.csv", s.requirePerm("admin.partners"), s.adminPayoutStatement)
	ad.Get("/payouts/:id/receipt", s.requirePerm("admin.partners"), s.adminPayoutReceipt)
	ad.Get("/funnel", s.requirePerm("admin.dashboard"), s.adminFunnel)
	ad.Get("/coupons", s.requirePerm("admin.plans"), s.adminCoupons)
	ad.Post("/coupons", s.requirePerm("admin.plans"), s.adminCreateCoupon)
	ad.Put("/coupons/:id", s.requirePerm("admin.plans"), s.adminUpdateCoupon)
	ad.Get("/referrals", s.requirePerm("admin.subscriptions"), s.adminReferrals)
	ad.Post("/referrals/:id/apply", s.requirePerm("admin.subscriptions"), s.adminApplyReferral)
	ad.Get("/notifications", s.requirePerm("admin.audit"), s.adminNotifications)
	ad.Post("/notifications/:id/retry", s.requirePerm("admin.audit"), s.adminRetryNotification)
	ad.Get("/audit", s.requirePerm("admin.audit"), s.adminAudit)
	ad.Get("/settings", s.requirePerm("admin.dashboard"), s.adminGetSettings)
	ad.Put("/settings/:key", s.requirePerm("admin.settings"), s.adminPutSetting)
	ad.Get("/export/:entity", s.requirePerm("admin.dashboard"), s.adminExport)

	app.Use(func(c *fiber.Ctx) error { return errNotFound })
}

// ---------------------------------------------------------------- Middlewares

func securityHeaders(c *fiber.Ctx) error {
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("X-Frame-Options", "DENY")
	c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(self)")
	c.Set("Cross-Origin-Opener-Policy", "same-origin")
	if strings.HasPrefix(c.Path(), "/api/") {
		c.Set("Cache-Control", "no-store")
		c.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	}
	return c.Next()
}

// csrfGuard: requisições que alteram estado e usam cookie de sessão precisam vir de uma
// origem permitida (Origin/Referer). Complementa o cookie SameSite=Lax.
func (s *Server) csrfGuard(c *fiber.Ctx) error {
	switch c.Method() {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		return c.Next()
	}
	if c.Cookies(sessionCookie) == "" {
		return c.Next() // sem sessão não há o que forjar (webhook, endpoints públicos, login)
	}
	origin := c.Get("Origin")
	if origin == "" {
		if ref := c.Get("Referer"); ref != "" {
			if u, err := url.Parse(ref); err == nil {
				origin = u.Scheme + "://" + u.Host
			}
		}
	}
	for _, o := range s.Cfg.AllowedOrigins {
		if strings.EqualFold(o, origin) {
			return c.Next()
		}
	}
	return apiErr(403, "csrf", "origem da requisição não permitida")
}

func (s *Server) limit(max int, window time.Duration, bucket string) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        max,
		Expiration: window,
		KeyGenerator: func(c *fiber.Ctx) string {
			return bucket + ":" + c.IP()
		},
		LimitReached: func(c *fiber.Ctx) error {
			return apiErr(429, "rate_limited", "muitas requisições; aguarde um pouco e tente novamente")
		},
		Next: func(c *fiber.Ctx) bool { return s.Cfg.Env == "test" && c.Get("X-Test-No-Limit") == "1" },
	})
}

func (s *Server) errorHandler(c *fiber.Ctx, err error) error {
	var ae *APIError
	if errors.As(err, &ae) {
		return c.Status(ae.Status).JSON(fiber.Map{"error": fiber.Map{"code": ae.Code, "message": ae.Message, "fields": ae.Fields}})
	}
	var fe *fiber.Error
	if errors.As(err, &fe) {
		return c.Status(fe.Code).JSON(fiber.Map{"error": fiber.Map{"code": "http_error", "message": fe.Message}})
	}
	s.Log.Error("erro interno", "path", c.Path(), "method", c.Method(), "rid", c.GetRespHeader("X-Request-Id"), "err", err)
	return c.Status(500).JSON(fiber.Map{"error": fiber.Map{"code": "internal", "message": "erro interno; tente novamente"}})
}
