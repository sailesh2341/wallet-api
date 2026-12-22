package main

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
)

var (
	ErrAccountNotFound       = errors.New("account not found")
	ErrInsufficientFunds     = errors.New("insufficient funds")
	ErrInvalidAmount         = errors.New("amount must be greater than zero")
	ErrInvalidAccountID      = errors.New("account ID must be positive")
	ErrSameAccount           = errors.New("source and destination accounts must differ")
	ErrIdempotencyConflict   = errors.New("idempotency key was already used with a different request")
	ErrBalanceOverflow       = errors.New("balance exceeds supported integer range")
	ErrInvalidIdempotencyKey = errors.New("idempotency key must be 128 characters or fewer")
)

type transferRequest struct {
	fromAccountID int64
	toAccountID   int64
	amountPaise   int64
}

type Wallet struct {
	mu             sync.RWMutex
	nextAccountID  int64
	balances       map[int64]int64
	idempotencyMap map[string]transferRequest
}

func NewWallet() *Wallet {
	return &Wallet{balances: make(map[int64]int64), idempotencyMap: make(map[string]transferRequest)}
}

func (w *Wallet) CreateAccount(ctx context.Context) (int64, error) {
	if err := ctx.Err(); err != nil { return 0, err }
	w.mu.Lock(); defer w.mu.Unlock()
	if w.nextAccountID == math.MaxInt64 { return 0, errors.New("account ID space exhausted") }
	w.nextAccountID++
	w.balances[w.nextAccountID] = 0
	return w.nextAccountID, nil
}

func (w *Wallet) Deposit(ctx context.Context, accountID, amountPaise int64) error {
	if err := ctx.Err(); err != nil { return err }
	if accountID <= 0 { return ErrInvalidAccountID }
	if amountPaise <= 0 { return ErrInvalidAmount }
	w.mu.Lock(); defer w.mu.Unlock()
	balance, exists := w.balances[accountID]
	if !exists { return ErrAccountNotFound }
	if balance > math.MaxInt64-amountPaise { return ErrBalanceOverflow }
	w.balances[accountID] = balance + amountPaise
	return nil
}

func (w *Wallet) Balance(ctx context.Context, accountID int64) (int64, error) {
	if err := ctx.Err(); err != nil { return 0, err }
	if accountID <= 0 { return 0, ErrInvalidAccountID }
	w.mu.RLock(); defer w.mu.RUnlock()
	balance, exists := w.balances[accountID]
	if !exists { return 0, ErrAccountNotFound }
	return balance, nil
}

func (w *Wallet) Transfer(ctx context.Context, fromAccountID, toAccountID, amountPaise int64, idempotencyKey string) (replayed bool, err error) {
	if err := ctx.Err(); err != nil { return false, err }
	if fromAccountID <= 0 || toAccountID <= 0 { return false, ErrInvalidAccountID }
	if fromAccountID == toAccountID { return false, ErrSameAccount }
	if amountPaise <= 0 { return false, ErrInvalidAmount }
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if len(idempotencyKey) > 128 { return false, ErrInvalidIdempotencyKey }

	w.mu.Lock(); defer w.mu.Unlock()
	request := transferRequest{fromAccountID: fromAccountID, toAccountID: toAccountID, amountPaise: amountPaise}
	if idempotencyKey != "" {
		if previous, exists := w.idempotencyMap[idempotencyKey]; exists {
			if previous != request { return false, ErrIdempotencyConflict }
			return true, nil
		}
	}
	fromBalance, fromExists := w.balances[fromAccountID]
	if !fromExists { return false, ErrAccountNotFound }
	toBalance, toExists := w.balances[toAccountID]
	if !toExists { return false, ErrAccountNotFound }
	if fromBalance < amountPaise { return false, ErrInsufficientFunds }
	if toBalance > math.MaxInt64-amountPaise { return false, ErrBalanceOverflow }
	w.balances[fromAccountID] = fromBalance - amountPaise
	w.balances[toAccountID] = toBalance + amountPaise
	if idempotencyKey != "" { w.idempotencyMap[idempotencyKey] = request }
	return false, nil
}
