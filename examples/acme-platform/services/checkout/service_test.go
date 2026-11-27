package checkout

import "testing"

func TestHandleCaptureOrder(t *testing.T) {
	if err := HandleCaptureOrder(nil, "ord_demo_1", 2500); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
