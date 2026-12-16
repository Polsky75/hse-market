package orders

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Polsky75/vyshmarket/internal/httpx"
	"github.com/Polsky75/vyshmarket/internal/model"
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
	mux.HandleFunc("POST /orders", s.handleCreate)
	mux.HandleFunc("GET /orders", s.handleList)
	mux.HandleFunc("GET /orders/{id}", s.handleGet)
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

	var request struct {
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
	}
	if err := httpx.ReadJSON(r, &request, 1<<20); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if request.Amount <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "amount должен быть больше нуля")
		return
	}

	order, err := s.store.Create(r.Context(), uid, request.Amount, request.Description)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "не удалось создать заказ")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, order)
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == "" {
		httpx.WriteError(w, http.StatusBadRequest, "заголовок X-User-ID обязателен")
		return
	}

	orders, err := s.store.List(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "не удалось прочитать заказы")
		return
	}
	if orders == nil {
		orders = []model.Order{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"orders": orders})
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	if uid == "" {
		httpx.WriteError(w, http.StatusBadRequest, "заголовок X-User-ID обязателен")
		return
	}

	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "номер заказа должен быть числом")
		return
	}

	order, err := s.store.Get(r.Context(), id, uid)
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "заказ не найден")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "не удалось прочитать заказ")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, order)
}
