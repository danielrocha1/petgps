package api

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// RunKeepAlive chama GET {API_BASE_URL}/api/healthz a cada KEEPALIVE_INTERVAL (14 min por padrão).
// O Render (plano grátis) desliga o serviço após 15 min sem requisições; a chamada passa pela URL pública,
// então conta como acesso. Só roda com URL https (em produção/Render), nunca no localhost.
func (s *Server) RunKeepAlive(ctx context.Context) {
	every, base := s.Cfg.KeepAlive, s.Cfg.APIBaseURL
	if every <= 0 || !strings.HasPrefix(base, "https://") {
		return
	}
	url := base + "/api/healthz"
	client := &http.Client{Timeout: 30 * time.Second}
	s.Log.Info("keep-alive ligado", "url", url, "intervalo", every.String())
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			s.Log.Warn("keep-alive: URL inválida", "url", url, "err", err)
			return
		}
		req.Header.Set("User-Agent", "petgps-keepalive")
		res, err := client.Do(req)
		if err != nil {
			s.Log.Warn("keep-alive falhou", "err", err)
			continue
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			s.Log.Warn("keep-alive: resposta inesperada", "status", res.StatusCode)
		}
	}
}
