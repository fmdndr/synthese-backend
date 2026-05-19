// File: internal/nutrition/server.go
package nutrition

import (
	"context"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/fmd/synthese/api/proto/gen/synthesepb"
)

// Server implements synthesepb.NutritionServiceServer over a Repository.
type Server struct {
	pb.UnimplementedNutritionServiceServer
	repo *Repository
}

// New returns a registrable gRPC handler.
func New(repo *Repository) *Server { return &Server{repo: repo} }

// LogMeal calculates macros for the supplied items, persists the meal, and
// returns the breakdown + per-meal macro split. The user row is upserted to
// satisfy the FK without coupling to an external "users" service.
func (s *Server) LogMeal(ctx context.Context, req *pb.LogMealRequest) (*pb.LogMealResponse, error) {
	uid, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid user_id: %v", err)
	}
	if len(req.GetItems()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "meal must contain at least one item")
	}

	breakdown, totals := Calculate(req.GetItems())

	if err := s.repo.EnsureUser(ctx, uid); err != nil {
		return nil, status.Errorf(codes.Internal, "ensure user: %v", err)
	}
	mealID, consumedAt, err := s.repo.InsertMeal(ctx, uid, req.GetDietProfile(), breakdown, totals)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert meal: %v", err)
	}

	return &pb.LogMealResponse{
		MealId:      mealID.String(),
		Totals:      totals,
		Breakdown:   breakdown,
		ActualSplit: ActualSplit(totals),
		TargetSplit: TargetSplit(req.GetDietProfile()),
		ConsumedAt:  consumedAt.UTC().Format(time.RFC3339),
	}, nil
}

// GetDailySummary returns the UTC-day aggregate for the given user.
func (s *Server) GetDailySummary(ctx context.Context, req *pb.DailySummaryRequest) (*pb.DailySummaryResponse, error) {
	uid, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid user_id: %v", err)
	}
	meals, totals, err := s.repo.DailyTotals(ctx, uid)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "daily totals: %v", err)
	}
	return &pb.DailySummaryResponse{
		Date:   time.Now().UTC().Format("2006-01-02"),
		Meals:  meals,
		Totals: totals,
	}, nil
}

