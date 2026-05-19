// File: cmd/nutrition/main.go
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	pb "github.com/fmd/synthese/api/proto/gen/synthesepb"
	"github.com/fmd/synthese/internal/nutrition"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("nutrition: fatal: %v", err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("DB_URL")
	if dsn == "" {
		return errors.New("DB_URL is not set")
	}
	addr := os.Getenv("NUTRITION_GRPC_ADDR")
	if addr == "" {
		addr = ":50051"
	}

	repo, err := nutrition.NewRepository(ctx, dsn)
	if err != nil {
		return err
	}
	defer repo.Close()

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	srv := grpc.NewServer()
	pb.RegisterNutritionServiceServer(srv, nutrition.New(repo))

	hs := health.NewServer()
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hs)
	reflection.Register(srv)

	serveErr := make(chan error, 1)
	go func() {
		log.Printf("nutrition: gRPC listening on %s", addr)
		serveErr <- srv.Serve(lis)
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		log.Printf("nutrition: shutdown signal received, draining...")
		srv.GracefulStop()
		log.Printf("nutrition: stopped cleanly")
		return nil
	}
}

