package usage

import (
	"strconv"
	"strings"
)

// Reads the prices from a list like "mistral-small-latest=0.1/0.3,mistral-medium-latest=0.4/2".
// The first number is the input price and the second number is the output price,
// in US dollars per million tokens.
func ParsePrices(list string) (map[string]Price, error) {
	prices := make(map[string]Price)

	for item := range strings.SplitSeq(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}

		model, values, ok := strings.Cut(item, "=")
		if !ok {
			return nil, ErrInvalidPrice
		}

		input, output, ok := strings.Cut(values, "/")
		if !ok {
			return nil, ErrInvalidPrice
		}

		inputPrice, err := strconv.ParseFloat(strings.TrimSpace(input), 64)
		if err != nil {
			return nil, ErrInvalidPrice
		}

		outputPrice, err := strconv.ParseFloat(strings.TrimSpace(output), 64)
		if err != nil {
			return nil, ErrInvalidPrice
		}

		prices[strings.TrimSpace(model)] = Price{Input: inputPrice, Output: outputPrice}
	}

	return prices, nil
}

// Reads OCR_PRICE: the price of Mistral OCR in US dollars per 1000 pages, for example "1".
// An empty value is 0. The cost of an OCR request is then 0, and a warning is logged.
func ParseOcrPrice(value string) (float64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}

	price, err := strconv.ParseFloat(value, 64)
	if err != nil || price < 0 {
		return 0, ErrInvalidOcrPrice
	}

	return price, nil
}
