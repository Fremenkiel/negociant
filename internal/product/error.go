package product

import "errors"

// A mapping error is shown on the review page, so the user can fix the mapping.
var (
	ErrInvalidMapping	= errors.New("The column mapping is not valid (INVALID_MAPPING)")
	ErrMissingName		= errors.New("Map one column to product_name (MISSING_NAME)")
	ErrMissingPrice		= errors.New("Map one column to net_price (MISSING_PRICE)")
	ErrMissingCase		= errors.New("Prices per case need a case_quantity column (MISSING_CASE)")
	ErrNoRows					= errors.New("No row has a name and a price (NO_ROWS)")
	ErrMissingSupplier	= errors.New("An import needs a supplier (MISSING_SUPPLIER)")
	ErrNotOpen				= errors.New("The suggestion is already merged or dismissed (NOT_OPEN)")
)
