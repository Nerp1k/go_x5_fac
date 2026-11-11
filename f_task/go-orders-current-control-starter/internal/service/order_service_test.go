package service_test

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOrderServiceCreateValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   order.CreateOrderInput
		wantErr bool
	}{
		{
			name: "valid order",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Keyboard", Quantity: 1, Price: 500000},
			}},
		},
		{
			name:    "no items",
			input:   order.CreateOrderInput{},
			wantErr: true,
		},
		{
			name: "empty item name",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "", Quantity: 1, Price: 100},
			}},
			wantErr: true,
		},
		{
			name: "whitespace item name",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "   ", Quantity: 1, Price: 100},
			}},
			wantErr: true,
		},
		{
			name: "zero quantity",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Mouse", Quantity: 0, Price: 100},
			}},
			wantErr: true,
		},
		{
			name: "negative quantity",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Mouse", Quantity: -1, Price: 100},
			}},
			wantErr: true,
		},
		{
			name: "zero price",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Mouse", Quantity: 1, Price: 0},
			}},
			wantErr: true,
		},
		{
			name: "negative price",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Mouse", Quantity: 1, Price: -100},
			}},
			wantErr: true,
		},
		{
			name: "one invalid item among valid items",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Keyboard", Quantity: 1, Price: 100},
				{Name: "Mouse", Quantity: 1, Price: 0},
			}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repository := newFakeRepository()
			svc := service.NewOrderService(repository)

			created, err := svc.Create(context.Background(), tt.input)

			if tt.wantErr {
				require.ErrorIs(t, err, order.ErrInvalidOrder)
				assert.Empty(t, created.ID)
				assert.Zero(t, repository.createCalls)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, int64(1), created.ID)
			assert.Equal(t, order.StatusNew, created.Status)
			assert.NotZero(t, created.CreatedAt)
			require.Len(t, created.History, 1)
			assert.Equal(t, order.StatusNew, created.History[0].Status)
			assert.WithinDuration(t, created.CreatedAt, created.History[0].ChangedAt, time.Second)
			assert.Equal(t, 1, repository.createCalls)
		})
	}
}

func TestOrderServiceCreateCalculatesTotalPrice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		items     []order.Item
		wantTotal int64
	}{
		{
			name:      "single item",
			items:     []order.Item{{Name: "Keyboard", Quantity: 1, Price: 500000}},
			wantTotal: 500000,
		},
		{
			name: "multiple items",
			items: []order.Item{
				{Name: "Keyboard", Quantity: 2, Price: 100},
				{Name: "Mouse", Quantity: 4, Price: 250},
			},
			wantTotal: 1200,
		},
		{
			name: "large values",
			items: []order.Item{
				{Name: "Laptop", Quantity: 3, Price: 1_250_000},
			},
			wantTotal: 3_750_000,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := service.NewOrderService(newFakeRepository())

			created, err := svc.Create(context.Background(), order.CreateOrderInput{Items: tt.items})

			require.NoError(t, err)
			assert.Equal(t, tt.wantTotal, created.TotalPrice)
			assert.Equal(t, tt.items, created.Items)
		})
	}
}

func TestOrderServiceCreateRepositoryError(t *testing.T) {
	t.Parallel()

	repository := newFakeRepository()
	repository.createErr = errors.New("storage is unavailable")
	svc := service.NewOrderService(repository)

	_, err := svc.Create(context.Background(), order.CreateOrderInput{Items: []order.Item{
		{Name: "Keyboard", Quantity: 1, Price: 100},
	}})

	require.ErrorIs(t, err, repository.createErr)
}

func TestOrderServiceGetByID(t *testing.T) {
	t.Parallel()

	storageErr := errors.New("storage failure")

	tests := []struct {
		name       string
		prepare    func(*fakeRepository)
		id         int64
		wantID     int64
		wantErr    error
		wantGetRun int
	}{
		{
			name: "existing order",
			prepare: func(r *fakeRepository) {
				r.seed(order.Order{ID: 7, Status: order.StatusNew})
			},
			id:         7,
			wantID:     7,
			wantGetRun: 1,
		},
		{
			name:       "missing order",
			id:         42,
			wantErr:    order.ErrOrderNotFound,
			wantGetRun: 1,
		},
		{
			name: "repository error",
			prepare: func(r *fakeRepository) {
				r.getErr = storageErr
			},
			id:         1,
			wantErr:    storageErr,
			wantGetRun: 1,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repository := newFakeRepository()
			if tt.prepare != nil {
				tt.prepare(repository)
			}
			svc := service.NewOrderService(repository)

			got, err := svc.GetByID(context.Background(), tt.id)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, got.ID)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.wantID, got.ID)
			}
			assert.Equal(t, tt.wantGetRun, repository.getCalls)
		})
	}
}

func TestOrderServiceList(t *testing.T) {
	t.Parallel()

	t.Run("returns all orders in creation order", func(t *testing.T) {
		t.Parallel()

		repository := newFakeRepository()
		repository.seed(
			order.Order{ID: 1, Status: order.StatusNew},
			order.Order{ID: 2, Status: order.StatusProcessing},
		)
		svc := service.NewOrderService(repository)

		got, err := svc.List(context.Background())

		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, int64(1), got[0].ID)
		assert.Equal(t, int64(2), got[1].ID)
		assert.Equal(t, 1, repository.listCalls)
	})

	t.Run("empty storage returns empty slice", func(t *testing.T) {
		t.Parallel()

		svc := service.NewOrderService(newFakeRepository())

		got, err := svc.List(context.Background())

		require.NoError(t, err)
		assert.Empty(t, got)
		assert.NotNil(t, got)
	})

	t.Run("repository error", func(t *testing.T) {
		t.Parallel()

		repository := newFakeRepository()
		repository.listErr = errors.New("storage failure")
		svc := service.NewOrderService(repository)

		got, err := svc.List(context.Background())

		require.ErrorIs(t, err, repository.listErr)
		assert.Nil(t, got)
	})
}

func TestOrderServiceUpdateStatus(t *testing.T) {
	t.Parallel()

	getErr := errors.New("storage failure")
	updateErr := errors.New("update failed")

	tests := []struct {
		name            string
		seed            bool
		id              int64
		current         order.Status
		target          order.Status
		getErr          error
		updateErr       error
		wantErr         error
		wantGetCalls    int
		wantUpdateCalls int
	}{
		{
			name:            "new to processing",
			seed:            true,
			id:              1,
			current:         order.StatusNew,
			target:          order.StatusProcessing,
			wantGetCalls:    1,
			wantUpdateCalls: 1,
		},
		{
			name:            "new to cancelled",
			seed:            true,
			id:              1,
			current:         order.StatusNew,
			target:          order.StatusCancelled,
			wantGetCalls:    1,
			wantUpdateCalls: 1,
		},
		{
			name:            "processing to completed",
			seed:            true,
			id:              1,
			current:         order.StatusProcessing,
			target:          order.StatusCompleted,
			wantGetCalls:    1,
			wantUpdateCalls: 1,
		},
		{
			name:            "processing to cancelled",
			seed:            true,
			id:              1,
			current:         order.StatusProcessing,
			target:          order.StatusCancelled,
			wantGetCalls:    1,
			wantUpdateCalls: 1,
		},
		{
			name:            "new to completed is not allowed",
			seed:            true,
			id:              1,
			current:         order.StatusNew,
			target:          order.StatusCompleted,
			wantErr:         order.ErrInvalidStatusTransition,
			wantGetCalls:    1,
			wantUpdateCalls: 0,
		},
		{
			name:            "new to new is not allowed",
			seed:            true,
			id:              1,
			current:         order.StatusNew,
			target:          order.StatusNew,
			wantErr:         order.ErrInvalidStatusTransition,
			wantGetCalls:    1,
			wantUpdateCalls: 0,
		},
		{
			name:            "processing to processing is not allowed",
			seed:            true,
			id:              1,
			current:         order.StatusProcessing,
			target:          order.StatusProcessing,
			wantErr:         order.ErrInvalidStatusTransition,
			wantGetCalls:    1,
			wantUpdateCalls: 0,
		},
		{
			name:            "completed is final",
			seed:            true,
			id:              1,
			current:         order.StatusCompleted,
			target:          order.StatusProcessing,
			wantErr:         order.ErrInvalidStatusTransition,
			wantGetCalls:    1,
			wantUpdateCalls: 0,
		},
		{
			name:            "cancelled is final",
			seed:            true,
			id:              1,
			current:         order.StatusCancelled,
			target:          order.StatusCompleted,
			wantErr:         order.ErrInvalidStatusTransition,
			wantGetCalls:    1,
			wantUpdateCalls: 0,
		},
		{
			name:            "unknown status is rejected before lookup",
			seed:            true,
			id:              1,
			current:         order.StatusNew,
			target:          order.Status("unknown"),
			wantErr:         order.ErrInvalidStatus,
			wantGetCalls:    0,
			wantUpdateCalls: 0,
		},
		{
			name:            "order not found",
			id:              99,
			current:         order.StatusNew,
			target:          order.StatusProcessing,
			wantErr:         order.ErrOrderNotFound,
			wantGetCalls:    1,
			wantUpdateCalls: 0,
		},
		{
			name:            "get repository error",
			seed:            true,
			id:              1,
			current:         order.StatusNew,
			target:          order.StatusProcessing,
			getErr:          getErr,
			wantErr:         getErr,
			wantGetCalls:    1,
			wantUpdateCalls: 0,
		},
		{
			name:            "update repository error",
			seed:            true,
			id:              1,
			current:         order.StatusNew,
			target:          order.StatusProcessing,
			updateErr:       updateErr,
			wantErr:         updateErr,
			wantGetCalls:    1,
			wantUpdateCalls: 1,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repository := newFakeRepository()
			createdAt := time.Now().UTC().Add(-time.Hour)

			if tt.seed {
				repository.seed(order.Order{
					ID:        1,
					Status:    tt.current,
					CreatedAt: createdAt,
					History: []order.StatusChange{
						{Status: tt.current, ChangedAt: createdAt},
					},
				})
			}
			repository.getErr = tt.getErr
			repository.updateErr = tt.updateErr

			svc := service.NewOrderService(repository)

			got, err := svc.UpdateStatus(context.Background(), tt.id, tt.target)

			assert.Equal(t, tt.wantGetCalls, repository.getCalls)
			assert.Equal(t, tt.wantUpdateCalls, repository.updateCalls)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, got.ID)

				if tt.seed {
					assert.Equal(t, tt.current, repository.items[1].Status)
					assert.Len(t, repository.items[1].History, 1)
				}
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.target, got.Status)
			require.Len(t, got.History, 2)
			assert.Equal(t, tt.target, got.History[1].Status)
			assert.False(t, got.History[1].ChangedAt.Before(got.History[0].ChangedAt))
			assert.Equal(t, got, repository.items[1])
		})
	}
}

func TestOrderServiceHistory(t *testing.T) {
	t.Parallel()

	t.Run("returns status changes in chronological order", func(t *testing.T) {
		t.Parallel()

		createdAt := time.Now().UTC().Add(-time.Hour)
		repository := newFakeRepository()
		repository.seed(order.Order{
			ID:        1,
			Status:    order.StatusProcessing,
			CreatedAt: createdAt,
			History: []order.StatusChange{
				{Status: order.StatusNew, ChangedAt: createdAt},
				{Status: order.StatusProcessing, ChangedAt: createdAt.Add(time.Minute)},
			},
		})
		svc := service.NewOrderService(repository)

		history, err := svc.History(context.Background(), 1)

		require.NoError(t, err)
		require.Len(t, history, 2)
		assert.Equal(t, order.StatusNew, history[0].Status)
		assert.Equal(t, order.StatusProcessing, history[1].Status)
		assert.False(t, history[0].ChangedAt.After(history[1].ChangedAt))
	})

	t.Run("history is appended after status update", func(t *testing.T) {
		t.Parallel()

		repository := newFakeRepository()
		repository.seed(order.Order{
			ID:     1,
			Status: order.StatusNew,
			History: []order.StatusChange{
				{Status: order.StatusNew, ChangedAt: time.Now().UTC()},
			},
		})
		svc := service.NewOrderService(repository)

		_, err := svc.UpdateStatus(context.Background(), 1, order.StatusProcessing)
		require.NoError(t, err)
		_, err = svc.UpdateStatus(context.Background(), 1, order.StatusCompleted)
		require.NoError(t, err)

		history, err := svc.History(context.Background(), 1)

		require.NoError(t, err)
		require.Len(t, history, 3)
		assert.Equal(t, order.StatusNew, history[0].Status)
		assert.Equal(t, order.StatusProcessing, history[1].Status)
		assert.Equal(t, order.StatusCompleted, history[2].Status)
		for i := 1; i < len(history); i++ {
			assert.False(t, history[i].ChangedAt.Before(history[i-1].ChangedAt))
		}
	})

	t.Run("returns a copy of history", func(t *testing.T) {
		t.Parallel()

		repository := newFakeRepository()
		repository.seed(order.Order{
			ID:     1,
			Status: order.StatusNew,
			History: []order.StatusChange{
				{Status: order.StatusNew, ChangedAt: time.Now().UTC()},
			},
		})
		svc := service.NewOrderService(repository)

		history, err := svc.History(context.Background(), 1)
		require.NoError(t, err)
		history[0].Status = order.StatusCancelled

		assert.Equal(t, order.StatusNew, repository.items[1].History[0].Status)
	})

	t.Run("missing order", func(t *testing.T) {
		t.Parallel()

		svc := service.NewOrderService(newFakeRepository())

		history, err := svc.History(context.Background(), 404)

		require.ErrorIs(t, err, order.ErrOrderNotFound)
		assert.Nil(t, history)
	})

	t.Run("repository error", func(t *testing.T) {
		t.Parallel()

		repository := newFakeRepository()
		repository.getErr = errors.New("storage failure")
		svc := service.NewOrderService(repository)

		history, err := svc.History(context.Background(), 1)

		require.ErrorIs(t, err, repository.getErr)
		assert.Nil(t, history)
	})
}

type fakeRepository struct {
	items  map[int64]order.Order
	nextID int64

	createErr error
	getErr    error
	listErr   error
	updateErr error

	createCalls int
	getCalls    int
	listCalls   int
	updateCalls int
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		items:  make(map[int64]order.Order),
		nextID: 1,
	}
}

func (r *fakeRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	r.createCalls++
	if r.createErr != nil {
		return order.Order{}, r.createErr
	}

	value.ID = r.nextID
	r.nextID++
	r.items[value.ID] = cloneOrder(value)

	return cloneOrder(value), nil
}

func (r *fakeRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	r.getCalls++
	if r.getErr != nil {
		return order.Order{}, r.getErr
	}

	value, ok := r.items[id]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}

	return cloneOrder(value), nil
}

func (r *fakeRepository) List(_ context.Context) ([]order.Order, error) {
	r.listCalls++
	if r.listErr != nil {
		return nil, r.listErr
	}

	ids := make([]int64, 0, len(r.items))
	for id := range r.items {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	result := make([]order.Order, 0, len(ids))
	for _, id := range ids {
		result = append(result, cloneOrder(r.items[id]))
	}

	return result, nil
}

func (r *fakeRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	r.updateCalls++
	if r.updateErr != nil {
		return order.Order{}, r.updateErr
	}

	if _, ok := r.items[value.ID]; !ok {
		return order.Order{}, order.ErrOrderNotFound
	}

	r.items[value.ID] = cloneOrder(value)

	return cloneOrder(value), nil
}

func (r *fakeRepository) seed(values ...order.Order) {
	for _, value := range values {
		if value.ID == 0 {
			value.ID = r.nextID
		}
		if value.ID >= r.nextID {
			r.nextID = value.ID + 1
		}
		r.items[value.ID] = cloneOrder(value)
	}
}

func cloneOrder(value order.Order) order.Order {
	value.Items = append([]order.Item(nil), value.Items...)
	value.History = append([]order.StatusChange(nil), value.History...)
	return value
}
