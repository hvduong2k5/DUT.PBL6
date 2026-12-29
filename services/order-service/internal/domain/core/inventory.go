package core

import "errors"

// ErrInsufficientStock means Inventory rejected the reserve without creating a reservation.
var ErrInsufficientStock = errors.New("INSUFFICIENT_STOCK")
