package payments

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Polsky75/vyshmarket/internal/httpx"
)

const userHeader = "X-User-ID"

type Server struct {
	store Store
}

func NewServer(store Store) *Server {
	return &Server{store: store}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts", s.handleCreate)
	mux.HandleFunc("GET /accounts", s.handleGet)
	mux.HandleFunc("POST /accounts/topup", s.handleTopUp)
	mux.HandleFunc("GET /healthz", httpx.Health)
	return mux
}

func userID(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get(userHeader))
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == "" {
		httpx.WriteError(w, http.StatusBadRequest, "заголовок X-User-ID обязателен")
		return
	}

	account, err := s.store.CreateAccount(r.Context(), uid)
	if errors.Is(err, ErrAccountExists) {
		httpx.WriteError(w, http.StatusConflict, "счёт уже существует")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "не удалось создать счёт")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, account)
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == "" {
		httpx.WriteError(w, http.StatusBadRequest, "заголовок X-User-ID обязателен")
		return
	}

	account, err := s.store.GetAccount(r.Context(), uid)
	if errors.Is(err, ErrAccountNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "счёт не найден")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "не удалось прочитать счёт")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, account)
}

func (s *Server) handleTopUp(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == "" {
		httpx.WriteError(w, http.StatusBadRequest, "заголовок X-User-ID обязателен")
		return
	}

	var request struct {
		Amount int64 `json:"amount"`
	}
	if err := httpx.ReadJSON(r, &request, 1<<20); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if request.Amount <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "amount должен быть больше нуля")
		return
	}

	account, err := s.store.TopUp(r.Context(), uid, request.Amount)
	if errors.Is(err, ErrAccountNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "счёт не найден")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "не удалось пополнить счёт")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, account)
}
