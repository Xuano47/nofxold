package types

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RoundToTick rounds price to the nearest exchange price tick.
func RoundToTick(price, tickSize float64) float64 {
	if price <= 0 || tickSize <= 0 {
		return price
	}
	return roundTickQuotient(price/tickSize) * tickSize
}

// AlignStopPrice rounds a protective stop onto the exchange tick without
// loosening its risk direction: long stops are rounded up, short stops down.
func AlignStopPrice(positionSide string, price, tickSize float64) float64 {
	if price <= 0 || tickSize <= 0 {
		return price
	}
	q := price / tickSize
	switch strings.ToUpper(strings.TrimSpace(positionSide)) {
	case "LONG":
		return ceilTickQuotient(q) * tickSize
	case "SHORT":
		return floorTickQuotient(q) * tickSize
	default:
		return roundTickQuotient(q) * tickSize
	}
}

// FormatTickPrice renders a tick-aligned price using the tick's decimal count.
func FormatTickPrice(price, tickSize float64) string {
	if tickSize <= 0 {
		return strconv.FormatFloat(price, 'f', -1, 64)
	}
	tickText := strconv.FormatFloat(tickSize, 'f', -1, 64)
	decimals := 0
	if dot := strings.IndexByte(tickText, '.'); dot >= 0 {
		decimals = len(tickText) - dot - 1
	}
	return fmt.Sprintf("%.*f", decimals, price)
}

func roundTickQuotient(q float64) float64 {
	return math.Round(q)
}

func ceilTickQuotient(q float64) float64 {
	n := math.Round(q)
	if quotientNearInteger(q, n) {
		return n
	}
	return math.Ceil(q)
}

func floorTickQuotient(q float64) float64 {
	n := math.Round(q)
	if quotientNearInteger(q, n) {
		return n
	}
	return math.Floor(q)
}

func quotientNearInteger(q, n float64) bool {
	scale := math.Max(1, math.Abs(n))
	return math.Abs(q-n) <= tickFloatEpsilon*scale
}

const tickFloatEpsilon = 1e-9
