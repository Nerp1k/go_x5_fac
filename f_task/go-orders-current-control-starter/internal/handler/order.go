package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"example.com/order-service/internal/order"
	"github.com/go-chi/chi/v5"
)

// createOrder godoc
//
//	@Summary Создать заказ
//	@Description Создаёт заказ, проверяет позиции и рассчитывает итоговую стоимость.
//	@Tags			orders
//	@Accept			json
//	@Produce		json
//	@Param			request	body		order.CreateOrderInput	true	"Позиции заказа"
//	@Success		201		{object}	order.Order
//	@Failure		400		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Router			/api/v1/orders [post]
func (h *Handler) createOrder(w http.ResponseWriter, r *http.Request) {
	var input order.CreateOrderInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	created, err := h.service.Create(r.Context(), input)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

// listOrders godoc
//
//	@Summary		Получить список заказов
//	@Description	Возвращает все заказы в порядке создания.
//	@Tags			orders
//	@Produce		json
//	@Success		200	{array}		order.Order
//	@Failure		500	{object}	ErrorResponse
//	@Router			/api/v1/orders [get]
func (h *Handler) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := h.service.List(r.Context())
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	if orders == nil {
		orders = []order.Order{}
	}

	writeJSON(w, http.StatusOK, orders)
}

// getOrder godoc
//
//	@Summary		Получить заказ по идентификатору
//	@Description	Возвращает заказ вместе с позициями и рассчитанной стоимостью.
//	@Tags			orders
//	@Produce		json
//	@Param			id	path		int	true	"Идентификатор заказа"
//	@Success		200	{object}	order.Order
//	@Failure		400	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Failure		500	{object}	ErrorResponse
//	@Router			/api/v1/orders/{id} [get]
func (h *Handler) getOrder(w http.ResponseWriter, r *http.Request) {
	id, err := parseOrderID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ORDER_ID", "invalid order id")
		return
	}

	value, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, value)
}

// updateStatus godoc
//
//	@Summary		Изменить статус заказа
//	@Description	Выполняет допустимый переход статуса и добавляет запись в историю.
//	@Tags			orders
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int							true	"Идентификатор заказа"
//	@Param			request	body		order.UpdateStatusInput	true	"Новый статус"
//	@Success		200		{object}	order.Order
//	@Failure		400		{object}	ErrorResponse
//	@Failure		404		{object}	ErrorResponse
//	@Failure		409		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Router			/api/v1/orders/{id}/status [patch]
func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	id, err := parseOrderID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ORDER_ID", "invalid order id")
		return
	}

	var input order.UpdateStatusInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	updated, err := h.service.UpdateStatus(r.Context(), id, input.Status)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

// orderHistory godoc
//
//	@Summary		Получить историю статусов заказа
//	@Description	Возвращает все изменения статуса в хронологическом порядке.
//	@Tags			orders
//	@Produce		json
//	@Param			id	path		int	true	"Идентификатор заказа"
//	@Success		200	{array}		order.StatusChange
//	@Failure		400	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Failure		500	{object}	ErrorResponse
//	@Router			/api/v1/orders/{id}/history [get]
func (h *Handler) orderHistory(w http.ResponseWriter, r *http.Request) {
	id, err := parseOrderID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ORDER_ID", "invalid order id")
		return
	}

	history, err := h.service.History(r.Context(), id)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	if history == nil {
		history = []order.StatusChange{}
	}

	writeJSON(w, http.StatusOK, history)
}

func parseOrderID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid order id")
	}
	return id, nil
}

func decodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return err
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON object")
	}

	return nil
}
