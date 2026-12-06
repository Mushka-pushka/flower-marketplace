package models

// Order statuses.
const (
	StatusPending   = "pending"
	StatusPaid      = "paid"
	StatusConfirmed = "confirmed"
	StatusPreparing = "preparing"
	StatusPacking   = "packing"
	StatusDelivery  = "delivery"
	StatusDelivered = "delivered"
	StatusCancelled = "cancelled"
)

// sellerNextStatus maps a status to the only status a seller may move the order to.
var sellerNextStatus = map[string]string{
	StatusPaid:      StatusConfirmed,
	StatusConfirmed: StatusPreparing,
	StatusPreparing: StatusPacking,
	StatusPacking:   StatusDelivery,
	StatusDelivery:  StatusDelivered,
}

// NextSellerStatus returns the status a seller may set after the given one.
func NextSellerStatus(current string) (string, bool) {
	next, ok := sellerNextStatus[current]
	return next, ok
}

// CancellableStatuses returns the statuses from which the given role may cancel an order.
// Admins may cancel any order that is not finished yet.
func CancellableStatuses(role string) []string {
	switch role {
	case "customer":
		return []string{StatusPending, StatusPaid}
	case "seller":
		return []string{StatusPending, StatusPaid, StatusConfirmed}
	case "admin":
		return []string{StatusPending, StatusPaid, StatusConfirmed, StatusPreparing, StatusPacking, StatusDelivery}
	default:
		return nil
	}
}
