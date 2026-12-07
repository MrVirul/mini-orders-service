package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeOrderRepository struct {
	menuItems   []MenuItem
	findErr     error
	created     *CreatedOrder
	createErr   error
	requestedID []int64
	draft       *NewOrder

	order      *Order
	getErr     error
	orders     []Order
	listErr    error
	listFilter ListOrdersOptions
}

func (f *fakeOrderRepository) FindMenuItems(_ context.Context, ids []int64) ([]MenuItem, error) {
	f.requestedID = ids
	return f.menuItems, f.findErr
}

func (f *fakeOrderRepository) Create(_ context.Context, order NewOrder) (*CreatedOrder, error) {
	f.draft = &order
	return f.created, f.createErr
}

func (f *fakeOrderRepository) FindByID(_ context.Context, _ int64) (*Order, error) {
	return f.order, f.getErr
}

func (f *fakeOrderRepository) List(_ context.Context, opts ListOrdersOptions) ([]Order, error) {
	f.listFilter = opts
	return f.orders, f.listErr
}

func newFakeOrderService(repo OrderRepository) *OrderService {
	return NewOrderService(func(*sql.DB) OrderRepository { return repo })
}

func validCreateOrderRequest() CreateOrderRequest {
	phone := "+447700900123"
	notes := "No onions please"
	return CreateOrderRequest{
		CustomerName:  "Asha Perera",
		CustomerPhone: &phone,
		OrderType:     OrderTypeTakeaway,
		Notes:         &notes,
		Items: []CreateOrderItemRequest{
			{MenuItemID: 1, Quantity: 2},
			{MenuItemID: 3, Quantity: 1},
		},
	}
}

func orderTenant() *RequestTenant {
	return &RequestTenant{Code: "pizza_palace", Currency: "GBP", DB: new(sql.DB)}
}

func TestOrderServiceCreate_Validation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*CreateOrderRequest)
	}{
		{name: "empty customer name", mutate: func(r *CreateOrderRequest) { r.CustomerName = "   " }},
		{name: "customer name too long", mutate: func(r *CreateOrderRequest) { r.CustomerName = strings.Repeat("a", 121) }},
		{name: "invalid order type", mutate: func(r *CreateOrderRequest) { r.OrderType = "PICKUP" }},
		{name: "phone too long", mutate: func(r *CreateOrderRequest) { phone := strings.Repeat("1", 33); r.CustomerPhone = &phone }},
		{name: "notes too long", mutate: func(r *CreateOrderRequest) { notes := strings.Repeat("n", 501); r.Notes = &notes }},
		{name: "no items", mutate: func(r *CreateOrderRequest) { r.Items = nil }},
		{name: "too many items", mutate: func(r *CreateOrderRequest) {
			items := make([]CreateOrderItemRequest, 101)
			for i := range items {
				items[i] = CreateOrderItemRequest{MenuItemID: 1, Quantity: 1}
			}
			r.Items = items
		}},
		{name: "zero menu item id", mutate: func(r *CreateOrderRequest) { r.Items[0].MenuItemID = 0 }},
		{name: "zero quantity", mutate: func(r *CreateOrderRequest) { r.Items[0].Quantity = 0 }},
		{name: "negative quantity", mutate: func(r *CreateOrderRequest) { r.Items[0].Quantity = -1 }},
		{name: "quantity too large", mutate: func(r *CreateOrderRequest) { r.Items[0].Quantity = 101 }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeOrderRepository{}
			svc := newFakeOrderService(repo)
			req := validCreateOrderRequest()
			tc.mutate(&req)

			order, err := svc.Create(context.Background(), orderTenant(), req)

			var validationErr *OrderValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("err = %v, want *OrderValidationError", err)
			}
			if order != nil {
				t.Fatalf("order = %+v, want nil", order)
			}
			if repo.draft != nil {
				t.Fatal("repository Create was called for an invalid request")
			}
		})
	}
}

func TestOrderServiceCreate_LooksUpPricesAndSnapshotsMenu(t *testing.T) {
	createdAt := time.Date(2026, 12, 7, 12, 30, 0, 0, time.UTC)
	repo := &fakeOrderRepository{
		menuItems: []MenuItem{
			{ID: 1, Name: "Margherita", PriceMinor: 899, Available: true},
			{ID: 3, Name: "Garlic Bread", PriceMinor: 399, Available: true},
		},
		created: &CreatedOrder{
			ID:          2,
			OrderNumber: "ORD-0002",
			Status:      OrderStatusPending,
			CreatedAt:   createdAt,
		},
	}
	svc := newFakeOrderService(repo)
	req := validCreateOrderRequest()
	req.CustomerName = "  Asha Perera  "
	req.Items = []CreateOrderItemRequest{{MenuItemID: 1, Quantity: 2}, {MenuItemID: 3, Quantity: 1}}

	order, err := svc.Create(context.Background(), orderTenant(), req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if len(repo.requestedID) != 2 || repo.requestedID[0] != 1 || repo.requestedID[1] != 3 {
		t.Fatalf("menu lookup ids = %v, want [1 3]", repo.requestedID)
	}
	if repo.draft == nil {
		t.Fatal("repository Create was not called")
	}
	if repo.draft.CustomerName != "Asha Perera" {
		t.Fatalf("stored name = %q, want trimmed name", repo.draft.CustomerName)
	}
	if repo.draft.TotalMinor != 2197 || len(repo.draft.Items) != 2 {
		t.Fatalf("draft = %+v, want total 2197 and two lines", repo.draft)
	}
	if repo.draft.Items[0] != (NewOrderItem{
		MenuItemID: 1, ItemName: "Margherita", UnitPriceMinor: 899, Quantity: 2, LineTotalMinor: 1798,
	}) {
		t.Fatalf("first draft line = %+v, want menu snapshot", repo.draft.Items[0])
	}

	if order.ID != 2 || order.OrderNumber != "ORD-0002" || order.Status != OrderStatusPending {
		t.Fatalf("order identity = %+v, want id 2 / ORD-0002 / PENDING", order)
	}
	if order.Currency != "GBP" || order.TotalMinor != 2197 {
		t.Fatalf("order = %+v, want GBP / total 2197", order)
	}
	if len(order.Items) != 2 || order.Items[0].Name != "Margherita" || order.Items[0].UnitPriceMinor != 899 {
		t.Fatalf("order items = %+v, want server-side menu snapshot", order.Items)
	}
	if !order.CreatedAt.Equal(createdAt) {
		t.Fatalf("created_at = %v, want %v", order.CreatedAt, createdAt)
	}
}

func TestOrderServiceCreate_RejectsUnknownOrUnavailableItem(t *testing.T) {
	tests := []struct {
		name   string
		items  []MenuItem
		want   MenuItemErrorReason
		menuID int64
	}{
		{
			name:   "unknown item",
			items:  []MenuItem{{ID: 1, Name: "Margherita", PriceMinor: 899, Available: true}},
			want:   MenuItemNotFound,
			menuID: 99,
		},
		{
			name:   "unavailable item",
			items:  []MenuItem{{ID: 3, Name: "Garlic Bread", PriceMinor: 399, Available: false}},
			want:   MenuItemUnavailable,
			menuID: 3,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeOrderRepository{menuItems: tc.items}
			svc := newFakeOrderService(repo)
			req := validCreateOrderRequest()
			req.Items = []CreateOrderItemRequest{{MenuItemID: tc.menuID, Quantity: 1}}

			order, err := svc.Create(context.Background(), orderTenant(), req)

			var itemErr *MenuItemError
			if !errors.As(err, &itemErr) {
				t.Fatalf("err = %v, want *MenuItemError", err)
			}
			if itemErr.MenuItemID != tc.menuID || itemErr.Reason != tc.want {
				t.Fatalf("item error = %+v, want id %d reason %q", itemErr, tc.menuID, tc.want)
			}
			if order != nil {
				t.Fatalf("order = %+v, want nil", order)
			}
			if repo.draft != nil {
				t.Fatal("repository Create was called for an invalid item")
			}
		})
	}
}

func TestOrderServiceCreate_MissingTenant(t *testing.T) {
	repo := &fakeOrderRepository{}
	svc := newFakeOrderService(repo)
	req := validCreateOrderRequest()

	if _, err := svc.Create(context.Background(), nil, req); !errors.Is(err, ErrTenantMissing) {
		t.Fatalf("nil tenant err = %v, want ErrTenantMissing", err)
	}
	if _, err := svc.Create(context.Background(), &RequestTenant{Code: "pizza_palace"}, req); !errors.Is(err, ErrTenantMissing) {
		t.Fatalf("nil DB err = %v, want ErrTenantMissing", err)
	}
}

func TestOrderServiceCreate_RepositoryErrors(t *testing.T) {
	findErr := errors.New("menu query failed")
	svc := newFakeOrderService(&fakeOrderRepository{findErr: findErr})

	if _, err := svc.Create(context.Background(), orderTenant(), validCreateOrderRequest()); !errors.Is(err, findErr) {
		t.Fatalf("find err = %v, want %v", err, findErr)
	}

	createErr := errors.New("insert failed")
	repo := &fakeOrderRepository{
		menuItems: []MenuItem{{ID: 1, Name: "Margherita", PriceMinor: 899, Available: true}},
		createErr: createErr,
	}
	svc = newFakeOrderService(repo)
	req := validCreateOrderRequest()
	req.Items = []CreateOrderItemRequest{{MenuItemID: 1, Quantity: 1}}

	if _, err := svc.Create(context.Background(), orderTenant(), req); !errors.Is(err, createErr) {
		t.Fatalf("create err = %v, want %v", err, createErr)
	}
}
