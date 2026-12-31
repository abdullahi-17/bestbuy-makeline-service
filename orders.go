package main

import "slices"

type Order struct {
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	Items      []Item `json:"items"`
	Status     Status `json:"status"`
}

type Status int

const (
	Pending Status = iota
	Processing
	Complete
)

type Item struct {
	Product  int     `json:"productId"`
	Quantity int     `json:"quantity"`
	Price    float64 `json:"price"`
}

type OrderRepo interface {
	GetPendingOrders() ([]Order, error)
	GetOrder(id string) (Order, error)
	InsertOrder(order Order) error
	UpdateOrder(order Order) error
}

type OrderService struct {
	repo OrderRepo
}

func NewOrderService(repo OrderRepo) *OrderService {
	return &OrderService{repo}
}

// A replay must match the original purchase even if fulfillment has advanced.
func checkReplay(repo OrderRepo, incoming Order) error {
	saved, err := repo.GetOrder(incoming.OrderID)
	if err != nil {
		return err
	}
	if saved.OrderID == "" {
		return errTransition
	}
	if saved.CustomerID != incoming.CustomerID || !slices.Equal(saved.Items, incoming.Items) {
		return errInvalid
	}
	return nil
}
