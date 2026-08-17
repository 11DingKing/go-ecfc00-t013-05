// Command patrol launches the Qilian Mountain protection coordination platform
// HTTP server together with its background rule-sweep worker.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"qilianpatrol/internal/api"
	"qilianpatrol/internal/config"
	"qilianpatrol/internal/domain"
	"qilianpatrol/internal/service"
	"qilianpatrol/internal/worker"
)

func main() {
	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "config.json"
	}
	raw, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	cfg := service.Config{
		HTTPAddr:                raw.HTTPAddr,
		TickInterval:            time.Duration(raw.TickInterval),
		FireTriageTimeout:       time.Duration(raw.FireTriageTimeout),
		TrackInterruptThreshold: time.Duration(raw.TrackInterruptThreshold),
		CameraVerifyDeadline:    time.Duration(raw.CameraVerifyDeadline),
		TrespassAssignDeadline:  time.Duration(raw.TrespassAssignDeadline),
		FireDedupWindow:         time.Duration(raw.FireDedupWindow),
		FireDedupRadius:         raw.FireDedupRadius,
		OfflineMaxRetry:         raw.OfflineMaxRetry,
		OfflineRetryBackoff:     time.Duration(raw.OfflineRetryBackoff),
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":59596"
	}

	notifier := domain.NewMemNotifier()
	container := service.NewContainer(cfg, domain.RealClock{}, domain.RandIDGenerator{}, notifier)
	w := worker.New(container)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go w.Run(ctx)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.NewRouter(container),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("patrol platform listening on %s", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
