package dbmodel

// getOrderSort get the "order sort" string based on order and sort
func getOrderSort(order string, sort string) string {
	orderStr := order
	if orderStr == "" {
		orderStr = "created_at"
	}

	sortStr := sort
	if sortStr == "" {
		sortStr = "desc"
	}

	return orderStr + " " + sortStr
}
