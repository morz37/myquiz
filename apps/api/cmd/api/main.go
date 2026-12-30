package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"myquiz/internal/config"
	"myquiz/internal/db"
	"myquiz/internal/httpx"
	"myquiz/internal/logger"
	"myquiz/internal/netsvc"
	"myquiz/internal/tlsauth"
)

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	log := logger.New(cfg.AppEnv)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Error("failed to open database", "err", err, "path", cfg.DBPath)
		os.Exit(1)
	}
	defer pool.Close()

	router := httpx.NewRouter(cfg, log, pool)

	srv := &http.Server{
		Addr:              cfg.BindAddr + ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	if cfg.HTTPS {
		if err := enableTLS(cfg, srv, log); err != nil {
			log.Error("failed to configure TLS", "err", err)
			os.Exit(1)
		}
	}

	go func() {
		scheme := "http"
		if cfg.HTTPS {
			scheme = "https"
		}
		log.Info("api listening", "addr", srv.Addr, "scheme", scheme, "env", cfg.AppEnv)
		var err error
		if cfg.HTTPS {
			// Certificate is already in srv.TLSConfig, so the file paths are empty.
			err = srv.ListenAndServeTLS("", "")
		} else {
			err = srv.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server error", "err", err)
			stop()
		}
	}()

	// While HTTPS is on, a tiny HTTP helper on port+1 lets a phone download and
	// trust the CA before switching to https (a plain page plus /ca.crt).
	if cfg.HTTPS {
		go serveCAHelper(cfg, log)
	}

	<-ctx.Done()
	log.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown failed", "err", err)
	}
}

// enableTLS loads (or creates) the local CA and installs a server certificate
// covering localhost, the Bonjour name and every LAN address.
func enableTLS(cfg config.Config, srv *http.Server, log *slog.Logger) error {
	hosts := tlsauth.Hosts{
		DNSNames:    []string{"localhost", netsvc.MDNSName()},
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	for _, ip := range netsvc.AllIPv4() {
		if parsed := net.ParseIP(ip); parsed != nil {
			hosts.IPAddresses = append(hosts.IPAddresses, parsed)
		}
	}

	mgr, err := tlsauth.Load(cfg.DataDir, hosts)
	if err != nil {
		return err
	}
	srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{mgr.Certificate()}, MinVersion: tls.VersionTLS12}
	log.Info("https enabled", "dns", hosts.DNSNames, "ips", hosts.IPAddresses)
	return nil
}

// serveCAHelper runs a plain-HTTP page on port+1 for CA download and trust.
func serveCAHelper(cfg config.Config, log *slog.Logger) {
	port, err := strconv.Atoi(cfg.Port)
	if err != nil {
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ca.crt", func(w http.ResponseWriter, r *http.Request) {
		if !tlsauth.WriteCA(w) {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, caHelperHTML, cfg.Port)
	})

	addr := cfg.BindAddr + ":" + strconv.Itoa(port+1)
	helper := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Info("ca helper listening", "addr", addr)
	if err := helper.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Warn("ca helper stopped", "err", err)
	}
}

const caHelperHTML = `<!doctype html>
<html lang="ru"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>myquiz — подключение</title></head>
<body style="font-family:-apple-system,sans-serif;max-width:36rem;margin:2rem auto;padding:0 1rem;line-height:1.5">
<h1>myquiz</h1>
<p>Чтобы играть, установите сертификат этого сервера — тогда камера и защищённое
соединение будут работать на вашем устройстве.</p>
<ol>
  <li><a href="/ca.crt"><b>Скачать сертификат (ca.crt)</b></a></li>
  <li><b>iPhone/iPad:</b> Настройки → «Профиль загружен» → Установить;
      затем Настройки → Основные → Об этом устройстве → Доверие сертификатам →
      включить «myquiz local CA».</li>
  <li><b>Android:</b> Настройки → Безопасность → Шифрование и учётные данные →
      Установить сертификат → Сертификат ЦС → выбрать ca.crt.</li>
  <li>Откройте <code>https://<ваш-адрес>:%s</code> и подключитесь к квизу.</li>
</ol>
</body></html>`
