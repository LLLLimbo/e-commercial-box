package pg

// NormalizePaging normalizes 1-based page and pageSize (clamped to maxSize when > 0) and returns SQL offset.
func NormalizePaging(page, pageSize, maxSize int) (int, int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	} else if maxSize > 0 && pageSize > maxSize {
		pageSize = maxSize
	}
	return page, pageSize, (page - 1) * pageSize
}
