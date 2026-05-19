// File: internal/vision/server.go
package vision

import (
	"context"
	"strings"

	pb "github.com/fmd/synthese/api/proto/gen/synthesepb"
)

// Server implements synthesepb.VisionServiceServer.
//
// In production this would call out to a real CV/LLM provider. For now we
// expose a deterministic mock so the rest of the system is testable end-to-end.
type Server struct {
	pb.UnimplementedVisionServiceServer
}

// New returns a ready-to-register gRPC handler.
func New() *Server { return &Server{} }

// ExtractFoods accepts either an image (bytes) or a free-text description and
// returns a plausible list of foods + grams. The mock prioritizes text input
// (cheap keyword scan); for image input it returns a sensible default plate.
func (s *Server) ExtractFoods(_ context.Context, req *pb.ExtractFoodsRequest) (*pb.ExtractFoodsResponse, error) {
	switch src := req.GetSource().(type) {
	case *pb.ExtractFoodsRequest_Text:
		items := extractFromText(src.Text)
		return &pb.ExtractFoodsResponse{Items: items, Confidence: textConfidence(items)}, nil

	case *pb.ExtractFoodsRequest_Image:
		// Mock: a "default plate" with a confidence proportional to payload size
		// (just so non-empty images don't all return identical confidence).
		conf := float32(0.55)
		if len(src.Image) > 50_000 {
			conf = 0.78
		}
		return &pb.ExtractFoodsResponse{
			Items: []*pb.FoodItem{
				{Name: "grilled chicken breast", Grams: 180},
				{Name: "white rice", Grams: 150},
				{Name: "broccoli", Grams: 80},
			},
			Confidence: conf,
		}, nil

	default:
		return &pb.ExtractFoodsResponse{Confidence: 0}, nil
	}
}

// extractFromText is a tiny keyword scanner for the mock. Real implementations
// would call an NLP model here.
func extractFromText(text string) []*pb.FoodItem {
	t := strings.ToLower(text)
	var out []*pb.FoodItem

	add := func(name string, grams float64) { out = append(out, &pb.FoodItem{Name: name, Grams: grams}) }

	if strings.Contains(t, "chicken") {
		add("grilled chicken breast", 200)
	}
	if strings.Contains(t, "rice") {
		add("white rice", 150)
	}
	if strings.Contains(t, "broccoli") {
		add("broccoli", 100)
	}
	if strings.Contains(t, "salmon") {
		add("salmon", 170)
	}
	if strings.Contains(t, "egg") {
		add("egg", 100) // ~ 2 large eggs
	}
	if strings.Contains(t, "banana") {
		add("banana", 120)
	}
	if strings.Contains(t, "oats") || strings.Contains(t, "oatmeal") {
		add("oats", 60)
	}
	return out
}

func textConfidence(items []*pb.FoodItem) float32 {
	if len(items) == 0 {
		return 0.1
	}
	// More matched items => higher mock confidence, capped at 0.95.
	c := 0.55 + 0.1*float32(len(items))
	if c > 0.95 {
		c = 0.95
	}
	return c
}

