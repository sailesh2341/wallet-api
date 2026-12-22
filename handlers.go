package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type API struct { wallet *Wallet }

func NewHandler(wallet *Wallet) http.Handler {
	api := &API{wallet: wallet}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts", api.createAccount)
	mux.HandleFunc("POST /accounts/{id}/deposit", api.deposit)
	mux.HandleFunc("GET /accounts/{id}/balance", api.balance)
	mux.HandleFunc("POST /transfers", api.transfer)
	return mux
}

type errorResponse struct { Error string `json:"error"` }

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil { return err }
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) { return errors.New("request body must contain exactly one JSON object") }
	return nil
}

func parseAccountID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 { return 0, ErrInvalidAccountID }
	return id, nil
}

func (a *API) createAccount(w http.ResponseWriter, r *http.Request) {
	id, err := a.wallet.CreateAccount(r.Context())
	if err != nil { writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "could not create account"}); return }
	writeJSON(w, http.StatusCreated, map[string]int64{"account_id": id, "balance_paise": 0})
}

func (a *API) deposit(w http.ResponseWriter, r *http.Request) {
	id, err := parseAccountID(r.PathValue("id"))
	if err != nil { writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()}); return }
	var request struct { AmountPaise int64 `json:"amount_paise"` }
	if err := decodeJSON(w, r, &request); err != nil { writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body: " + err.Error()}); return }
	if err := a.wallet.Deposit(r.Context(), id, request.AmountPaise); err != nil { writeWalletError(w, err); return }
	balance, err := a.wallet.Balance(r.Context(), id)
	if err != nil { writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "could not read balance"}); return }
	writeJSON(w, http.StatusOK, map[string]int64{"account_id": id, "balance_paise": balance})
}

func (a *API) balance(w http.ResponseWriter, r *http.Request) {
	id, err := parseAccountID(r.PathValue("id"))
	if err != nil { writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()}); return }
	balance, err := a.wallet.Balance(r.Context(), id)
	if err != nil { writeWalletError(w, err); return }
	writeJSON(w, http.StatusOK, map[string]int64{"account_id": id, "balance_paise": balance})
}

func (a *API) transfer(w http.ResponseWriter, r *http.Request) {
	var request struct {
		FromAccountID int64 `json:"from_account_id"`
		ToAccountID int64 `json:"to_account_id"`
		AmountPaise int64 `json:"amount_paise"`
	}
	if err := decodeJSON(w, r, &request); err != nil { writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body: " + err.Error()}); return }
	replayed, err := a.wallet.Transfer(r.Context(), request.FromAccountID, request.ToAccountID, request.AmountPaise, strings.TrimSpace(r.Header.Get("Idempotency-Key")))
	if err != nil { writeWalletError(w, err); return }
	writeJSON(w, http.StatusOK, map[string]any{"message": "transfer successful", "idempotent_replay": replayed})
}

func writeWalletError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidAmount), errors.Is(err, ErrInvalidAccountID), errors.Is(err, ErrSameAccount), errors.Is(err, ErrInvalidIdempotencyKey):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case errors.Is(err, ErrAccountNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: err.Error()})
	case errors.Is(err, ErrInsufficientFunds), errors.Is(err, ErrIdempotencyConflict), errors.Is(err, ErrBalanceOverflow):
		writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
	}
}
