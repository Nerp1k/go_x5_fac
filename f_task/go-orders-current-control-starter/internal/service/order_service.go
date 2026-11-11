package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	if err := validateItems(input.Items); err != nil {
		return order.Order{}, err
	}

	items := append([]order.Item(nil), input.Items...)
	var total int64
	for _, item := range items {
		total += item.Total()
	}

	now := time.Now().UTC()
	value := order.Order{
		Items:      items,
		TotalPrice: total,
		Status:     order.StatusNew,
		CreatedAt:  now,
		History: []order.StatusChange{
			{Status: order.StatusNew, ChangedAt: now},
		},
	}

	return s.repository.Create(ctx, value)
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	if !status.Valid() {
		return order.Order{}, fmt.Errorf("%w: %q", order.ErrInvalidStatus, status)
	}

	value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}

	if value.Status.IsFinal() {
		return order.Order{}, fmt.Errorf(
			"%w: order status %s is final",
			order.ErrInvalidStatusTransition,
			value.Status,
		)
	}

	if !value.Status.CanTransitionTo(status) {
		return order.Order{}, fmt.Errorf(
			"%w: %s -> %s",
			order.ErrInvalidStatusTransition,
			value.Status,
			status,
		)
	}

	value.Status = status
	value.History = append(value.History, order.StatusChange{
		Status:    status,
		ChangedAt: time.Now().UTC(),
	})

	return s.repository.Update(ctx, value)
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	return append([]order.StatusChange(nil), value.History...), nil
}

func validateItems(items []order.Item) error {
	if len(items) == 0 {
		return fmt.Errorf("%w: order must contain at least one item", order.ErrInvalidOrder)
	}

	for i, item := range items {
		if strings.TrimSpace(item.Name) == "" {
			return fmt.Errorf("%w: item %d: name must not be empty", order.ErrInvalidOrder, i+1)
		}
		if item.Quantity <= 0 {
			return fmt.Errorf("%w: item %d: quantity must be greater than zero", order.ErrInvalidOrder, i+1)
		}
		if item.Price <= 0 {
			return fmt.Errorf("%w: item %d: price must be greater than zero", order.ErrInvalidOrder, i+1)
		}
	}

	return nil
}
