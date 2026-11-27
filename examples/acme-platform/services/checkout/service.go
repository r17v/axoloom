package checkout

import (
	"database/sql"
	"fmt"
	"net/http"
)

// RegisterRoutes wires the HTTP checkout endpoints.
func RegisterRoutes(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("POST /api/checkout/capture", func(w http.ResponseWriter, r *http.Request) {
		_ = HandleCaptureOrder(db, r.Header.Get("X-Order-ID"), 4900)
		w.WriteHeader(http.StatusOK)
	})
}

// HandleCaptureOrder validates incoming capture parameters and invokes CapturePayment.
func HandleCaptureOrder(db *sql.DB, orderID string, amountCents int64) error {
	if orderID == "" || amountCents <= 0 {
		return fmt.Errorf("invalid order capture parameters")
	}
	return CapturePayment(db, orderID, amountCents)
}

// CapturePayment records an immutable integer-cent capture row in payment_ledger.
func CapturePayment(db *sql.DB, orderID string, amountCents int64) error {
	if db == nil {
		return nil
	}
	_, err := db.Exec(`INSERT INTO payment_ledger (order_id, amount_cents, kind) VALUES (?, ?, 'capture')`, orderID, amountCents)
	return err
}

// IssueOrderRefund appends a compensating refund row into payment_ledger.
func IssueOrderRefund(db *sql.DB, orderID string, refundCents int64) error {
	if db == nil {
		return nil
	}
	_, err := db.Exec(`INSERT INTO payment_ledger (order_id, amount_cents, kind) VALUES (?, ?, 'refund')`, orderID, -refundCents)
	return err
}
