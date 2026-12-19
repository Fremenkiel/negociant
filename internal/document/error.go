package document

import "errors"

var (
	ErrUnsupported	= errors.New("The file is not a CSV, XLSX, PDF or image (UNSUPPORTED_FILE)")
	ErrOldExcel			= errors.New("Old Excel files (.xls) can not be read. Save the file as XLSX (OLD_EXCEL)")
	ErrNoTable			= errors.New("The file has no table with a header row (NO_TABLE)")
)
