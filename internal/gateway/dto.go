// File: internal/gateway/dto.go
//
// JSON DTOs spoken by the KMP frontend. Kept separate from protobuf messages
// so we never leak proto field naming/quirks into the public REST API.
package gateway

// LogMealRequestJSON: POST /api/v1/meals
//
//	{
//	  "items": [ {"food": "grilled chicken breast", "grams": 200 } ],
//	  "diet":  "standard" | "keto" | "high_protein"
//	}
type LogMealRequestJSON struct {
	Items []FoodItemJSON `json:"items"`
	Diet  string         `json:"diet,omitempty"`
}

type FoodItemJSON struct {
	Food  string  `json:"food"`
	Grams float64 `json:"grams"`
}

// MealFromVisionRequestJSON: POST /api/v1/meals/from-vision
//
// Exactly one of image_base64 / text must be set.
type MealFromVisionRequestJSON struct {
	ImageBase64 string `json:"image_base64,omitempty"`
	Text        string `json:"text,omitempty"`
	Diet        string `json:"diet,omitempty"`
}

// MacroSummaryJSON mirrors pb.MacroSummary in idiomatic JSON.
type MacroSummaryJSON struct {
	Kcal     int32 `json:"kcal"`
	ProteinG int32 `json:"protein_g"`
	CarbsG   int32 `json:"carbs_g"`
	FatsG    int32 `json:"fats_g"`
}

type MacroSplitJSON struct {
	ProteinPct int32 `json:"protein_pct"`
	CarbsPct   int32 `json:"carbs_pct"`
	FatsPct    int32 `json:"fats_pct"`
}

type BreakdownItemJSON struct {
	Food     string           `json:"food"`
	Grams    float64          `json:"grams"`
	Macros   MacroSummaryJSON `json:"macros"`
	Resolved bool             `json:"resolved"`
}

// LogMealResponseJSON is the canonical 201 body for a logged meal.
type LogMealResponseJSON struct {
	ID          string              `json:"id"`
	Totals      MacroSummaryJSON    `json:"totals"`
	Breakdown   []BreakdownItemJSON `json:"breakdown"`
	ActualSplit MacroSplitJSON      `json:"actual_split"`
	TargetSplit MacroSplitJSON      `json:"target_split"`
	ConsumedAt  string              `json:"consumed_at"`
	// Set on /from-vision so the client can show "AI thinks…" prompts.
	VisionConfidence *float32 `json:"vision_confidence,omitempty"`
}

type DailySummaryJSON struct {
	Date   string           `json:"date"`
	Meals  int32            `json:"meals"`
	Totals MacroSummaryJSON `json:"totals"`
}

