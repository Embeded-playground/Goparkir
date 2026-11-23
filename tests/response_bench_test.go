package tests

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/handler"
)

func BenchmarkResponseEnvelopeSerialization(b *testing.B) {
	type payload struct {
		SlotID     string  `json:"slot_id"`
		IsOccupied bool    `json:"is_occupied"`
		Confidence float64 `json:"confidence"`
	}

	data := payload{
		SlotID:     "Slot_1",
		IsOccupied: true,
		Confidence: 0.96,
	}

	envelope := handler.ResponseEnvelope[payload]{
		RequestID:  "req-40h8x9p3qj4r7s8t9v0w1x2y3l",
		StatusCode: 200,
		Status:     "success",
		Message:    "Slot state retrieved successfully",
		Data:       &data,
		Error:      nil,
		Meta: handler.ResponseMeta{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			LatencyMs: 1.25,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := json.Marshal(envelope)
		if err != nil {
			b.Fatal(err)
		}
	}
}
