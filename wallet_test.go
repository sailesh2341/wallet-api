package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func newTestWallet(t *testing.T) *Wallet { t.Helper(); return NewWallet() }
func mustCreateAccount(t *testing.T, wallet *Wallet) int64 {
	t.Helper(); id, err := wallet.CreateAccount(context.Background()); if err != nil { t.Fatal(err) }; return id
}
func mustBalance(t *testing.T, wallet *Wallet, id int64) int64 {
	t.Helper(); balance, err := wallet.Balance(context.Background(), id); if err != nil { t.Fatal(err) }; return balance
}

func TestSuccessfulTransfer(t *testing.T) {
	wallet := newTestWallet(t); from := mustCreateAccount(t, wallet); to := mustCreateAccount(t, wallet)
	if err := wallet.Deposit(context.Background(), from, 10_000); err != nil { t.Fatal(err) }
	replayed, err := wallet.Transfer(context.Background(), from, to, 4_000, "")
	if err != nil { t.Fatalf("transfer should succeed: %v", err) }; if replayed { t.Fatal("first transfer must not be marked as a replay") }
	if got := mustBalance(t, wallet, from); got != 6_000 { t.Fatalf("source balance = %d, want 6000", got) }
	if got := mustBalance(t, wallet, to); got != 4_000 { t.Fatalf("destination balance = %d, want 4000", got) }
}

func TestTransferRejectedForInsufficientFunds(t *testing.T) {
	wallet := newTestWallet(t); from := mustCreateAccount(t, wallet); to := mustCreateAccount(t, wallet)
	if err := wallet.Deposit(context.Background(), from, 1_000); err != nil { t.Fatal(err) }
	_, err := wallet.Transfer(context.Background(), from, to, 2_000, "")
	if !errors.Is(err, ErrInsufficientFunds) { t.Fatalf("error = %v, want ErrInsufficientFunds", err) }
	if got := mustBalance(t, wallet, from); got != 1_000 { t.Fatalf("source balance changed after rejected transfer: %d", got) }
	if got := mustBalance(t, wallet, to); got != 0 { t.Fatalf("destination balance changed after rejected transfer: %d", got) }
}

func TestIdempotencyAndPayloadConflict(t *testing.T) {
	wallet := newTestWallet(t); from := mustCreateAccount(t, wallet); to := mustCreateAccount(t, wallet)
	if err := wallet.Deposit(context.Background(), from, 5_000); err != nil { t.Fatal(err) }
	if replayed, err := wallet.Transfer(context.Background(), from, to, 1_000, "payment-123"); err != nil || replayed { t.Fatalf("first request: replayed=%v err=%v", replayed, err) }
	if replayed, err := wallet.Transfer(context.Background(), from, to, 1_000, "payment-123"); err != nil || !replayed { t.Fatalf("retry: replayed=%v err=%v", replayed, err) }
	if _, err := wallet.Transfer(context.Background(), from, to, 2_000, "payment-123"); !errors.Is(err, ErrIdempotencyConflict) { t.Fatalf("reused key with different payload: got %v", err) }
	if got := mustBalance(t, wallet, from); got != 4_000 { t.Fatalf("source balance = %d, want 4000", got) }
	if got := mustBalance(t, wallet, to); got != 1_000 { t.Fatalf("destination balance = %d, want 1000", got) }
}

func TestConcurrentTransfersPreserveMoney(t *testing.T) {
	wallet := newTestWallet(t); from := mustCreateAccount(t, wallet); to := mustCreateAccount(t, wallet)
	const initialBalance = int64(10_000); const transferAmount = int64(1_000); const attempts = 20
	if err := wallet.Deposit(context.Background(), from, initialBalance); err != nil { t.Fatal(err) }
	var wg sync.WaitGroup; var succeeded atomic.Int64; var insufficient atomic.Int64; var unexpected error; var unexpectedMu sync.Mutex
	for i := 0; i < attempts; i++ { wg.Add(1); go func() { defer wg.Done(); _, err := wallet.Transfer(context.Background(), from, to, transferAmount, ""); switch {
		case err == nil: succeeded.Add(1)
		case errors.Is(err, ErrInsufficientFunds): insufficient.Add(1)
		default: unexpectedMu.Lock(); if unexpected == nil { unexpected = err }; unexpectedMu.Unlock()
	} }() }
	wg.Wait(); if unexpected != nil { t.Fatalf("unexpected concurrent transfer error: %v", unexpected) }
	if got := succeeded.Load(); got != 10 { t.Fatalf("successful transfers = %d, want 10", got) }
	if got := insufficient.Load(); got != 10 { t.Fatalf("rejected transfers = %d, want 10", got) }
	fromBalance := mustBalance(t, wallet, from); toBalance := mustBalance(t, wallet, to)
	if fromBalance < 0 || fromBalance+toBalance != initialBalance { t.Fatalf("money not conserved: source=%d destination=%d", fromBalance, toBalance) }
}

func TestHTTPHandlers(t *testing.T) {
	wallet := newTestWallet(t); handler := NewHandler(wallet)
	create := httptest.NewRecorder(); handler.ServeHTTP(create, httptest.NewRequest(http.MethodPost, "/accounts", nil))
	if create.Code != http.StatusCreated { t.Fatalf("create status = %d, want 201", create.Code) }
	var created struct { AccountID int64 `json:"account_id"` }
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil { t.Fatal(err) }; if created.AccountID <= 0 { t.Fatalf("invalid account ID: %d", created.AccountID) }
	badDeposit := httptest.NewRecorder(); handler.ServeHTTP(badDeposit, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/accounts/%d/deposit", created.AccountID), strings.NewReader(`{"amount_paise":0}`)))
	if badDeposit.Code != http.StatusBadRequest { t.Fatalf("invalid deposit status = %d, want 400", badDeposit.Code) }
}
