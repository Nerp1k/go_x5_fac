package order

import "time"

type Status string

const (
	StatusNew        Status = "new"
	StatusProcessing Status = "processing"
	StatusCompleted  Status = "completed"
	StatusCancelled  Status = "cancelled"
)

func (s Status) Valid() bool {
	switch s {
	case StatusNew, StatusProcessing, StatusCompleted, StatusCancelled:
		return true
	default:
		return false
	}
}

// IsFinal reports whether no further status transitions are allowed.
func (s Status) IsFinal() bool {
	return s == StatusCompleted || s == StatusCancelled
}

// CanTransitionTo reports whether the service allows a transition from s to next.
func (s Status) CanTransitionTo(next Status) bool {
	switch s {
	case StatusNew:
		return next == StatusProcessing || next == StatusCancelled
	case StatusProcessing:
		return next == StatusCompleted || next == StatusCancelled
	default:
		return false
	}
}

type Item struct {
	Name     string `json:"name" example:"Keyboard"`
	Quantity int    `json:"quantity" example:"1"`
	Price    int64  `json:"price" example:"500000"`
}

// Total returns the item cost in the smallest currency units.
func (i Item) Total() int64 {
	return i.Price * int64(i.Quantity)
}

type StatusChange struct {
	Status    Status    `json:"status" example:"processing"`
	ChangedAt time.Time `json:"changed_at"`
}

type Order struct {
	ID         int64          `json:"id" example:"1"`
	Items      []Item         `json:"items"`
	TotalPrice int64          `json:"total_price" example:"500000"`
	Status     Status         `json:"status" example:"new"`
	CreatedAt  time.Time      `json:"created_at"`
	History    []StatusChange `json:"-"`
}

type CreateOrderInput struct {
	Items []Item `json:"items"`
}

type UpdateStatusInput struct {
	Status Status `json:"status" example:"processing"`
}
