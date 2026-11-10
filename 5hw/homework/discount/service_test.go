package discount

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePercent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		percent int
		wantErr error
	}{
		{name: "zero is valid", percent: 0, wantErr: nil},
		{name: "ten is valid", percent: 10, wantErr: nil},
		{name: "one hundred is valid", percent: 100, wantErr: nil},
		{name: "negative is invalid", percent: -1, wantErr: ErrInvalidPercent},
		{name: "above one hundred is invalid", percent: 101, wantErr: ErrInvalidPercent},
		{name: "large negative is invalid", percent: -100, wantErr: ErrInvalidPercent},
		{name: "large percent is invalid", percent: 1000, wantErr: ErrInvalidPercent},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := ValidatePercent(tc.percent)

			if tc.wantErr != nil {
				require.Error(t, err)
				require.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
		})
	}
}

func TestApply(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		price   int
		percent int
		want    int
		wantErr error
	}{
		{
			name:    "regular discount",
			price:   1000,
			percent: 10,
			want:    900,
		},
		{
			name:    "zero discount keeps the price",
			price:   500,
			percent: 0,
			want:    500,
		},
		{
			name:    "full discount makes the item free",
			price:   500,
			percent: 100,
			want:    0,
		},
		{
			name:    "zero price is allowed",
			price:   0,
			percent: 15,
			want:    0,
		},
		{
			name:    "result is rounded down to whole units",
			price:   99,
			percent: 10,
			want:    89,
		},
		{
			name:    "negative price is rejected",
			price:   -100,
			percent: 10,
			want:    0,
			wantErr: ErrNegativePrice,
		},
		{
			name:    "negative percent is rejected",
			price:   100,
			percent: -1,
			want:    0,
			wantErr: ErrInvalidPercent,
		},
		{
			name:    "percent above one hundred is rejected",
			price:   100,
			percent: 101,
			want:    0,
			wantErr: ErrInvalidPercent,
		},
		{
			name:    "negative price is reported before invalid percent",
			price:   -1,
			percent: 101,
			want:    0,
			wantErr: ErrNegativePrice,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := Apply(tc.price, tc.percent)

			if tc.wantErr != nil {
				require.Error(t, err)
				require.ErrorIs(t, err, tc.wantErr)
				assert.Zero(t, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestFinalPrice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		items   []Item
		want    int
		wantErr error
	}{
		{
			name:  "empty list",
			items: nil,
			want:  0,
		},
		{
			name:  "empty slice",
			items: []Item{},
			want:  0,
		},
		{
			name: "single item",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
			},
			want: 900,
		},
		{
			name: "several valid items",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
				{Price: 500, DiscountPercent: 0},
				{Price: 250, DiscountPercent: 100},
				{Price: 99, DiscountPercent: 50},
			},
			want: 1449,
		},
		{
			name: "items with zero prices",
			items: []Item{
				{Price: 0, DiscountPercent: 0},
				{Price: 0, DiscountPercent: 100},
			},
			want: 0,
		},
		{
			name: "item with negative price",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
				{Price: -100, DiscountPercent: 0},
			},
			want:    0,
			wantErr: ErrNegativePrice,
		},
		{
			name: "item with invalid discount",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
				{Price: 500, DiscountPercent: 101},
			},
			want:    0,
			wantErr: ErrInvalidPercent,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := FinalPrice(tc.items)

			if tc.wantErr != nil {
				require.Error(t, err)
				require.ErrorIs(t, err, tc.wantErr)
				assert.Zero(t, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
