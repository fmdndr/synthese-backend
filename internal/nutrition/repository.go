// File: internal/nutrition/repository.go
package nutrition

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/fmd/synthese/api/proto/gen/synthesepb"
)

// Repository owns the Nutrition Service's PostgreSQL connection pool.
// No other service is allowed to touch this database directly — they must go
// through this service's gRPC API.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository opens a pgxpool against the supplied DSN.
func NewRepository(ctx context.Context, dsn string) (*Repository, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse DB_URL: %w", err)
	}
	cfg.MaxConns = 20
	cfg.MinConns = 2
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 10 * time.Minute

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(pingCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect pgxpool: %w", err)
	}
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return &Repository{pool: pool}, nil
}

// Close releases all pooled connections.
func (r *Repository) Close() {
	if r.pool != nil {
		r.pool.Close()
	}
}

// EnsureUser upserts the user row keyed by UUID. Authentication is owned by the
// Gateway (stateless JWT) — this just guarantees the FK target exists.
func (r *Repository) EnsureUser(ctx context.Context, id uuid.UUID) error {
	const q = `INSERT INTO users (id) VALUES ($1) ON CONFLICT (id) DO NOTHING`
	_, err := r.pool.Exec(ctx, q, id)
	return err
}

// InsertMeal persists a calculated meal and returns the generated id + timestamp.
func (r *Repository) InsertMeal(
	ctx context.Context,
	userID uuid.UUID,
	dietProfile pb.DietProfile,
	breakdown []*pb.MealItemBreakdown,
	totals *pb.MacroSummary,
) (uuid.UUID, time.Time, error) {
	itemsJSON, err := json.Marshal(breakdown)
	if err != nil {
		return uuid.Nil, time.Time{}, fmt.Errorf("marshal items: %w", err)
	}

	const q = `
		INSERT INTO meals (
			user_id, items, diet_profile,
			total_kcal, total_protein_g, total_carbs_g, total_fats_g
		)
		VALUES ($1, $2::jsonb, $3, $4, $5, $6, $7)
		RETURNING id, consumed_at
	`
	var (
		id  uuid.UUID
		at  time.Time
	)
	err = r.pool.QueryRow(ctx, q,
		userID, itemsJSON, int16(dietProfile),
		totals.GetKcal(), totals.GetProteinG(), totals.GetCarbsG(), totals.GetFatsG(),
	).Scan(&id, &at)
	if err != nil {
		return uuid.Nil, time.Time{}, fmt.Errorf("insert meal: %w", err)
	}
	return id, at, nil
}

// DailyTotals aggregates the user's UTC-day meals.
func (r *Repository) DailyTotals(ctx context.Context, userID uuid.UUID) (int32, *pb.MacroSummary, error) {
	const q = `
		SELECT
			COUNT(*),
			COALESCE(SUM(total_kcal), 0),
			COALESCE(SUM(total_protein_g), 0),
			COALESCE(SUM(total_carbs_g), 0),
			COALESCE(SUM(total_fats_g), 0)
		FROM meals
		WHERE user_id = $1
		  AND consumed_at >= date_trunc('day', NOW() AT TIME ZONE 'UTC')
		  AND consumed_at <  date_trunc('day', NOW() AT TIME ZONE 'UTC') + INTERVAL '1 day'
	`
	var (
		count                                int32
		kcal, proteinG, carbsG, fatsG        int32
	)
	if err := r.pool.QueryRow(ctx, q, userID).Scan(&count, &kcal, &proteinG, &carbsG, &fatsG); err != nil {
		return 0, nil, fmt.Errorf("daily totals: %w", err)
	}
	return count, &pb.MacroSummary{
		Kcal: kcal, ProteinG: proteinG, CarbsG: carbsG, FatsG: fatsG,
	}, nil
}

