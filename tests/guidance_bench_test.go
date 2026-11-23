package tests

import (
	"testing"

	"github.com/Embeded-playground/Goparkir/internal/service"
)

func BenchmarkCalculateGuidance(b *testing.B) {
	svc := service.NewGuidanceService(nil)
	// Typical scenario: 7 occupied slots out of 15
	occ := map[string]bool{
		"Slot_1": true, "Slot_3": true, "Slot_4": true,
		"Slot_6": true, "Slot_8": true, "Slot_9": true, "Slot_12": true,
	}
	locked := map[string]bool{
		"Slot_2": true, // Locked by operator
	}
	slots := createTestSlots(occ, locked)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := svc.CalculateGuidance(slots)
		if res == nil {
			b.Fatal("nil guidance result")
		}
	}
}
