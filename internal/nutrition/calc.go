// File: internal/nutrition/calc.go
package nutrition

import (
	"math"
	"strings"

	pb "github.com/fmd/synthese/api/proto/gen/synthesepb"
)

// macros100g holds the per-100g macro profile of a food.
type macros100g struct {
	kcal, proteinG, carbsG, fatsG float64
}

// foodDB is the in-memory nutrition reference. Real deployments would back this
// with a curated dataset (USDA, etc.) — kept inline here for self-containment.
var foodDB = map[string]macros100g{
	"chicken breast":         {165, 31, 0, 4},
	"grilled chicken breast": {165, 31, 0, 4},
	"broccoli":               {34, 3, 7, 0},
	"white rice":             {130, 3, 28, 0},
	"brown rice":             {112, 3, 24, 1},
	"rice":                   {130, 3, 28, 0},
	"egg":                    {155, 13, 1, 11},
	"oats":                   {389, 17, 66, 7},
	"banana":                 {89, 1, 23, 0},
	"apple":                  {52, 0, 14, 0},
	"salmon":                 {208, 20, 0, 13},
	"olive oil":              {884, 0, 0, 100},
	"almonds":                {579, 21, 22, 50},
	"greek yogurt":           {59, 10, 4, 0},
	"sweet potato":           {86, 2, 20, 0},
	"avocado":                {160, 2, 9, 15},
	"beef":                   {250, 26, 0, 15},
}

// Calculate resolves each input item against foodDB and aggregates totals.
// Unknown foods are returned with Resolved=false and zero macros instead of
// failing the whole request — this is friendlier for an AI-first frontend.
func Calculate(items []*pb.FoodItem) ([]*pb.MealItemBreakdown, *pb.MacroSummary) {
	out := make([]*pb.MealItemBreakdown, 0, len(items))
	totals := &pb.MacroSummary{}

	for _, it := range items {
		if it == nil {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(it.GetName()))
		row := &pb.MealItemBreakdown{
			Name:   it.GetName(),
			Grams:  it.GetGrams(),
			Macros: &pb.MacroSummary{},
		}

		ref, ok := foodDB[key]
		if !ok || it.GetGrams() <= 0 {
			out = append(out, row)
			continue
		}

		f := it.GetGrams() / 100.0
		row.Macros = &pb.MacroSummary{
			Kcal:     int32(math.Round(ref.kcal * f)),
			ProteinG: int32(math.Round(ref.proteinG * f)),
			CarbsG:   int32(math.Round(ref.carbsG * f)),
			FatsG:    int32(math.Round(ref.fatsG * f)),
		}
		row.Resolved = true

		totals.Kcal += row.Macros.Kcal
		totals.ProteinG += row.Macros.ProteinG
		totals.CarbsG += row.Macros.CarbsG
		totals.FatsG += row.Macros.FatsG

		out = append(out, row)
	}
	return out, totals
}

// ActualSplit returns the percent of total kcal coming from each macro.
// Atwater factors: protein/carbs = 4 kcal/g, fat = 9 kcal/g.
func ActualSplit(m *pb.MacroSummary) *pb.MacroSplit {
	pK := float64(m.GetProteinG()) * 4
	cK := float64(m.GetCarbsG()) * 4
	fK := float64(m.GetFatsG()) * 9
	total := pK + cK + fK
	if total <= 0 {
		return &pb.MacroSplit{}
	}
	return &pb.MacroSplit{
		ProteinPct: int32(math.Round(pK / total * 100)),
		CarbsPct:   int32(math.Round(cK / total * 100)),
		FatsPct:    int32(math.Round(fK / total * 100)),
	}
}

// TargetSplit returns the canonical kcal-split for a given diet profile.
// These are intentionally simple, well-known targets — the goal is to give the
// KMP client something to render goal-vs-actual, not to dispense medical advice.
func TargetSplit(p pb.DietProfile) *pb.MacroSplit {
	switch p {
	case pb.DietProfile_DIET_PROFILE_KETOGENIC:
		return &pb.MacroSplit{ProteinPct: 20, CarbsPct: 5, FatsPct: 75}
	case pb.DietProfile_DIET_PROFILE_HIGH_PROTEIN:
		return &pb.MacroSplit{ProteinPct: 40, CarbsPct: 35, FatsPct: 25}
	default:
		return &pb.MacroSplit{ProteinPct: 30, CarbsPct: 40, FatsPct: 30}
	}
}

