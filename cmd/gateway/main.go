// File: cmd/gateway/main.go
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/fmd/synthese/api/proto/gen/synthesepb"
	"github.com/fmd/synthese/internal/auth"
	"github.com/fmd/synthese/internal/gateway"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("gateway: fatal: %v", err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ---- Config (env-driven, Kubernetes-friendly) ------------------------
	httpAddr := envOr("HTTP_ADDR", ":8080")
	nutritionAddr := envOr("NUTRITION_GRPC_ADDR", "nutrition:50051")
	visionAddr := envOr("VISION_GRPC_ADDR", "vision:50052")

	jwtSecret := os.Getenv("JWT_SECRET")
	validator, err := auth.NewValidator(jwtSecret)
	if err != nil {
		return err
	}

	// ---- gRPC clients (insecure inside the cluster; mTLS would live here) -
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	nutritionConn, err := grpc.NewClient(nutritionAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer func() { _ = nutritionConn.Close() }()

	visionConn, err := grpc.NewClient(visionAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer func() { _ = visionConn.Close() }()
	_ = dialCtx // reserved for future blocking health probe

	h := &gateway.Handler{
		Nutrition: pb.NewNutritionServiceClient(nutritionConn),
		Vision:    pb.NewVisionServiceClient(visionConn),
	}

	// ---- Router ----------------------------------------------------------
	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(chimw.Timeout(15 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(gateway.JWTAuth(validator))
		h.Mount(r)
	})

	// ---- Server ----------------------------------------------------------
	srv := &http.Server{
		Addr:              httpAddr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// ---- Run + graceful shutdown -----------------------------------------
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("gateway: REST listening on %s (nutrition=%s, vision=%s)",
			httpAddr, nutritionAddr, visionAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		log.Printf("gateway: shutdown signal received, draining...")
	}

	shutdownCtx, cancel2 := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel2()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	log.Printf("gateway: stopped cleanly")
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

