package service

import (
	"context"
	"errors"
	"testing"
)

func TestListOrdersOptionsNormalize(t *testing.T) {
	tests := []struct {
		name    string
		opts    ListOrdersOptions
		want    ListOrdersOptions
		wantErr bool
	}{
		{
			name: "defaults limit and offset",
			opts: ListOrdersOptions{},
			want: ListOrdersOptions{Limit: DefaultOrderListLimit},
		},
		{
			name: "keeps valid filters",
			opts: ListOrdersOptions{Status: OrderStatusPreparing, Limit: 5, Offset: 10},
			want: ListOrdersOptions{Status: OrderStatusPreparing, Limit: 5, Offset: 10},
		},
		{
			name: "trims status",
			opts: ListOrdersOptions{Status: " " + OrderStatusPending + " "},
			want: ListOrdersOptions{Status: OrderStatusPending, Limit: DefaultOrderListLimit},
		},
		{
			name: "caps limit",
			opts: ListOrdersOptions{Limit: 500},
			want: ListOrdersOptions{Limit: MaxOrderListLimit},
		},
		{
			name:    "rejects unknown status",
			opts:    ListOrdersOptions{Status: "SHIPPED"},
			wantErr: true,
		},
		{
			name:    "rejects negative limit",
			opts:    ListOrdersOptions{Limit: -1},
			wantErr: true,
		},
		{
			name:    "rejects negative offset",
			opts:    ListOrdersOptions{Offset: -1},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.opts.Normalize()
			if tc.wantErr {
				var validationErr *OrderValidationError
				if !errors.As(err, &validationErr) {
					t.Fatalf("err = %v, want *OrderValidationError", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Normalize: %v", err)
			}
			if got != tc.want {
				t.Fatalf("opts = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestOrderServiceGet(t *testing.T) {
	t.Run("returns order with tenant currency", func(t *testing.T) {
		repo := &fakeOrderRepository{order: &Order{
			ID:           1,
			OrderNumber:  "ORD-0001",
			Status:       OrderStatusConfirmed,
			OrderType:    OrderTypeTakeaway,
			CustomerName: "Seed Customer",
			TotalMinor:   1798,
			Items:        []OrderItem{{MenuItemID: 1, Name: "Margherita", UnitPriceMinor: 899, Quantity: 2, LineTotalMinor: 1798}},
		}}
		svc := newFakeOrderService(repo)

		order, err := svc.Get(context.Background(), orderTenant(), 1)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if order.Currency != "GBP" || len(order.Items) != 1 || order.Items[0].Name != "Margherita" {
			t.Fatalf("order = %+v, want GBP order with Margherita line", order)
		}
	})

	t.Run("missing tenant", func(t *testing.T) {
		svc := newFakeOrderService(&fakeOrderRepository{})
		if _, err := svc.Get(context.Background(), nil, 1); !errors.Is(err, ErrTenantMissing) {
			t.Fatalf("err = %v, want ErrTenantMissing", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		svc := newFakeOrderService(&fakeOrderRepository{getErr: ErrOrderNotFound})
		if _, err := svc.Get(context.Background(), orderTenant(), 99); !errors.Is(err, ErrOrderNotFound) {
			t.Fatalf("err = %v, want ErrOrderNotFound", err)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		repo := &fakeOrderRepository{}
		svc := newFakeOrderService(repo)
		if _, err := svc.Get(context.Background(), orderTenant(), 0); !errors.Is(err, ErrOrderNotFound) {
			t.Fatalf("err = %v, want ErrOrderNotFound", err)
		}
		if repo.order != nil {
			t.Fatal("repository was called for an invalid id")
		}
	})
}

func TestOrderServiceList(t *testing.T) {
	t.Run("normalizes and returns tenant currency", func(t *testing.T) {
		repo := &fakeOrderRepository{orders: []Order{
			{ID: 2, OrderNumber: "ORD-0002"},
			{ID: 1, OrderNumber: "ORD-0001"},
		}}
		svc := newFakeOrderService(repo)

		orders, err := svc.List(context.Background(), orderTenant(), ListOrdersOptions{Status: OrderStatusPending, Limit: 500})
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if repo.listFilter.Status != OrderStatusPending || repo.listFilter.Limit != MaxOrderListLimit {
			t.Fatalf("repository filter = %+v, want normalized options", repo.listFilter)
		}
		if len(orders) != 2 || orders[0].Currency != "GBP" || orders[1].Currency != "GBP" {
			t.Fatalf("orders = %+v, want GBP on every order", orders)
		}
	})

	t.Run("validation error does not query the repository", func(t *testing.T) {
		repo := &fakeOrderRepository{}
		svc := newFakeOrderService(repo)

		if _, err := svc.List(context.Background(), orderTenant(), ListOrdersOptions{Status: "SHIPPED"}); err == nil {
			t.Fatal("List succeeded, want validation error")
		}
		if repo.listFilter != (ListOrdersOptions{}) {
			t.Fatalf("repository filter = %+v, want no call", repo.listFilter)
		}
	})

	t.Run("nil result becomes an empty slice", func(t *testing.T) {
		svc := newFakeOrderService(&fakeOrderRepository{})
		orders, err := svc.List(context.Background(), orderTenant(), ListOrdersOptions{})
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if orders == nil || len(orders) != 0 {
			t.Fatalf("orders = %#v, want empty slice", orders)
		}
	})

	t.Run("missing tenant", func(t *testing.T) {
		svc := newFakeOrderService(&fakeOrderRepository{})
		if _, err := svc.List(context.Background(), nil, ListOrdersOptions{}); !errors.Is(err, ErrTenantMissing) {
			t.Fatalf("err = %v, want ErrTenantMissing", err)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		wantErr := errors.New("db down")
		svc := newFakeOrderService(&fakeOrderRepository{listErr: wantErr})
		if _, err := svc.List(context.Background(), orderTenant(), ListOrdersOptions{}); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}
