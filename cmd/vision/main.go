// File: cmd/vision/main.go
package main

import (
	"context"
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
	"github.com/fmd/synthese/internal/vision"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("vision: fatal: %v", err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	addr := os.Getenv("VISION_GRPC_ADDR")
	if addr == "" {
		addr = ":50052"
	}

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	srv := grpc.NewServer()
	pb.RegisterVisionServiceServer(srv, vision.New())

	// Kubernetes liveness/readiness probes hit grpc.health.v1.
	hs := health.NewServer()
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hs)

	// Reflection makes grpcurl-style debugging trivial in dev clusters.
	reflection.Register(srv)

	serveErr := make(chan error, 1)
	go func() {
		log.Printf("vision: gRPC listening on %s", addr)
		serveErr <- srv.Serve(lis)
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		log.Printf("vision: shutdown signal received, draining...")
		srv.GracefulStop()
		log.Printf("vision: stopped cleanly")
		return nil
	}
}

