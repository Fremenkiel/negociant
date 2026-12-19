package usage

import "fmt"

// The price of a model in US dollars per million tokens.
type Price struct {
	Input,
	Output	float64
}

// The use of the model since a point in time.
type Summary struct {
	Model				string
	Requests,
	Tokens,
	CostMicros	int64
}

// Formats a cost in micro dollars (one millionth of a dollar), for example "$0.0012".
func FormatCost(micros int64) string {
	return fmt.Sprintf("$%.4f", float64(micros) / 1_000_000)
}
