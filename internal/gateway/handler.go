// File: internal/gateway/handler.go
package gateway

import (
	"encoding/base64"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	pb "github.com/fmd/synthese/api/proto/gen/synthesepb"
)

// Handler holds the gRPC clients used to translate REST -> gRPC.
//
// We deliberately accept the generated *Client interfaces so unit tests can
// inject fakes without spinning up real gRPC servers.
type Handler struct {
	Nutrition pb.NutritionServiceClient
	Vision    pb.VisionServiceClient
}

// Mount attaches all v1 routes onto an existing chi router (after middleware).
func (h *Handler) Mount(r chi.Router) {
	r.Post("/meals", h.logMeal)
	r.Post("/meals/from-vision", h.logMealFromVision)
	r.Get("/meals/summary", h.dailySummary)
}

// ---- POST /api/v1/meals ----------------------------------------------------

func (h *Handler) logMeal(w http.ResponseWriter, r *http.Request) {
	uid, ok := userIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB
	var req LogMealRequestJSON
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "items must not be empty")
		return
	}

	pbItems := make([]*pb.FoodItem, 0, len(req.Items))
	for _, it := range req.Items {
		pbItems = append(pbItems, &pb.FoodItem{Name: it.Food, Grams: it.Grams})
	}

	resp, err := h.Nutrition.LogMeal(r.Context(), &pb.LogMealRequest{
		UserId:      uid.String(),
		Items:       pbItems,
		DietProfile: parseDiet(req.Diet),
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "nutrition service unavailable")
		return
	}
	writeJSON(w, http.StatusCreated, toLogMealResponseJSON(resp, nil))
}

// ---- POST /api/v1/meals/from-vision ----------------------------------------

func (h *Handler) logMealFromVision(w http.ResponseWriter, r *http.Request) {
	uid, ok := userIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 8<<20) // 8 MiB for images
	var req MealFromVisionRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	visReq := &pb.ExtractFoodsRequest{}
	switch {
	case req.ImageBase64 != "":
		raw, err := base64.StdEncoding.DecodeString(req.ImageBase64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "image_base64 is not valid base64")
			return
		}
		visReq.Source = &pb.ExtractFoodsRequest_Image{Image: raw}
	case req.Text != "":
		visReq.Source = &pb.ExtractFoodsRequest_Text{Text: req.Text}
	default:
		writeError(w, http.StatusBadRequest, "provide image_base64 or text")
		return
	}

	visResp, err := h.Vision.ExtractFoods(r.Context(), visReq)
	if err != nil {
		writeError(w, http.StatusBadGateway, "vision service unavailable")
		return
	}
	if len(visResp.GetItems()) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "vision could not identify any food")
		return
	}

	nutrResp, err := h.Nutrition.LogMeal(r.Context(), &pb.LogMealRequest{
		UserId:      uid.String(),
		Items:       visResp.GetItems(),
		DietProfile: parseDiet(req.Diet),
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "nutrition service unavailable")
		return
	}

	conf := visResp.GetConfidence()
	writeJSON(w, http.StatusCreated, toLogMealResponseJSON(nutrResp, &conf))
}

// ---- GET /api/v1/meals/summary ---------------------------------------------

func (h *Handler) dailySummary(w http.ResponseWriter, r *http.Request) {
	uid, ok := userIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	resp, err := h.Nutrition.GetDailySummary(r.Context(), &pb.DailySummaryRequest{
		UserId: uid.String(),
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "nutrition service unavailable")
		return
	}
	writeJSON(w, http.StatusOK, DailySummaryJSON{
		Date:   resp.GetDate(),
		Meals:  resp.GetMeals(),
		Totals: toMacroJSON(resp.GetTotals()),
	})
}

// ---- Helpers ---------------------------------------------------------------

func parseDiet(s string) pb.DietProfile {
	switch s {
	case "keto", "ketogenic":
		return pb.DietProfile_DIET_PROFILE_KETOGENIC
	case "high_protein", "high-protein":
		return pb.DietProfile_DIET_PROFILE_HIGH_PROTEIN
	default:
		return pb.DietProfile_DIET_PROFILE_STANDARD
	}
}

func toMacroJSON(m *pb.MacroSummary) MacroSummaryJSON {
	if m == nil {
		return MacroSummaryJSON{}
	}
	return MacroSummaryJSON{
		Kcal:     m.GetKcal(),
		ProteinG: m.GetProteinG(),
		CarbsG:   m.GetCarbsG(),
		FatsG:    m.GetFatsG(),
	}
}

func toSplitJSON(s *pb.MacroSplit) MacroSplitJSON {
	if s == nil {
		return MacroSplitJSON{}
	}
	return MacroSplitJSON{
		ProteinPct: s.GetProteinPct(),
		CarbsPct:   s.GetCarbsPct(),
		FatsPct:    s.GetFatsPct(),
	}
}

func toLogMealResponseJSON(r *pb.LogMealResponse, visionConf *float32) LogMealResponseJSON {
	items := make([]BreakdownItemJSON, 0, len(r.GetBreakdown()))
	for _, it := range r.GetBreakdown() {
		items = append(items, BreakdownItemJSON{
			Food:     it.GetName(),
			Grams:    it.GetGrams(),
			Macros:   toMacroJSON(it.GetMacros()),
			Resolved: it.GetResolved(),
		})
	}
	return LogMealResponseJSON{
		ID:               r.GetMealId(),
		Totals:           toMacroJSON(r.GetTotals()),
		Breakdown:        items,
		ActualSplit:      toSplitJSON(r.GetActualSplit()),
		TargetSplit:      toSplitJSON(r.GetTargetSplit()),
		ConsumedAt:       r.GetConsumedAt(),
		VisionConfidence: visionConf,
	}
}

