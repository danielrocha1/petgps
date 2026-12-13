// Comando petgps: servidor HTTP, worker de notificações, migrations e dados de demonstração.
//
//	petgps serve     — API + worker + manutenção (padrão)
//	petgps api       — somente API
//	petgps worker    — somente worker de notificações e manutenção
//	petgps migrate   — aplica migrations e sai
//	petgps seed-demo — cria dados de demonstração fictícios (não use em produção)
//	petgps seed-showcase — popula ~4 meses de operação fictícia para visualizar painéis (não use em produção)
//	petgps create-admin <email> <nome> — cria SUPER_ADMIN (senha via PETGPS_ADMIN_PASSWORD)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"petgps/internal/api"
	"petgps/internal/config"
	"petgps/internal/db"
	"petgps/internal/mercadopago"
	"petgps/internal/notify"
	"petgps/internal/storage"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(log); err != nil {
		log.Error("falha", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuração: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("banco de dados: %w", err)
	}
	defer pool.Close()
	applied, err := db.Migrate(ctx, pool)
	if err != nil {
		return err
	}
	if len(applied) > 0 {
		log.Info("migrations aplicadas", "versions", applied)
	}
	if cmd == "migrate" {
		return nil
	}

	var store storage.Storage
	switch cfg.StorageDriver {
	case "s3":
		store, err = storage.NewS3(cfg.S3Endpoint, cfg.S3Bucket, cfg.S3AccessKey, cfg.S3SecretKey, cfg.S3PublicBaseURL)
		if err != nil {
			return err
		}
	default:
		store = &storage.Local{Dir: cfg.StorageLocalDir, BaseURL: cfg.APIBaseURL + "/media"}
	}
	mp := mercadopago.New(cfg.MPBaseURL, cfg.MPAccessToken)
	if !mp.Configured() {
		log.Warn("MP_ACCESS_TOKEN ausente: pagamentos desativados (modo desenvolvimento)")
	}
	srv, err := api.New(cfg, pool, log, mp, store)
	if err != nil {
		return err
	}

	switch cmd {
	case "seed-demo":
		if cfg.IsProd() {
			return errors.New("seed-demo não pode ser executado em produção")
		}
		return srv.SeedDemo(ctx)
	case "seed-showcase":
		if cfg.IsProd() {
			return errors.New("seed-showcase não pode ser executado em produção")
		}
		return srv.SeedShowcase(ctx)
	case "create-admin":
		if len(os.Args) < 4 {
			return errors.New("uso: petgps create-admin <email> <nome>")
		}
		return srv.CreateAdmin(ctx, os.Args[2], os.Args[3], os.Getenv("PETGPS_ADMIN_PASSWORD"))
	}

	runAPI := cmd == "serve" || cmd == "api"
	runWorker := (cmd == "serve" && cfg.WorkerEnabled) || cmd == "worker"
	if !runAPI && !runWorker {
		return fmt.Errorf("comando desconhecido: %s", cmd)
	}

	if runWorker {
		senders := map[notify.Channel]notify.Sender{}
		if cfg.SMTPHost != "" {
			senders[notify.Email] = &notify.SMTPSender{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.MailFrom}
		} else {
			log.Warn("SMTP_HOST ausente: e-mails serão apenas registrados no log (modo desenvolvimento)")
			senders[notify.Email] = &notify.LogSender{Log: log}
		}
		if cfg.WhatsAppToken != "" && cfg.WhatsAppPhoneNumberID != "" {
			senders[notify.WhatsApp] = &notify.WhatsAppSender{Token: cfg.WhatsAppToken, PhoneNumberID: cfg.WhatsAppPhoneNumberID, Lang: cfg.WhatsAppTemplateLang}
		}
		senders[notify.Push] = &notify.PushSender{Pool: pool, Keys: srv.VAPIDKeys, Subscriber: cfg.VAPIDSubscriber}
		w := &notify.Worker{Pool: pool, Senders: senders, BaseURL: cfg.PublicBaseURL, Log: log}
		go w.Run(ctx, 2*time.Second)
		go srv.RunMaintenance(ctx)
		log.Info("worker iniciado")
	}

	if runAPI {
		errCh := make(chan error, 1)
		go func() { errCh <- srv.App.Listen(cfg.HTTPAddr) }()
		log.Info("API ouvindo", "addr", cfg.HTTPAddr, "env", cfg.Env)
		go srv.RunKeepAlive(ctx)
		select {
		case err := <-errCh:
			return err
		case <-ctx.Done():
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.App.ShutdownWithContext(shutdownCtx)
	}
	<-ctx.Done()
	return nil
}
