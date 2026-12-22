package types

import "testing"

func TestAlignStopPrice(t *testing.T) {
	tests := []struct {
		name  string
		side  string
		price float64
		tick  float64
		want  float64
	}{
		{"short rounds down without loosening", "SHORT", 1480.0067, 0.01, 1480.00},
		{"long rounds up without loosening", "LONG", 1480.0067, 0.01, 1480.01},
		{"short exact tick stays stable", "SHORT", 1480.01, 0.01, 1480.01},
		{"long exact tick stays stable", "LONG", 1480.01, 0.01, 1480.01},
		{"non-decimal tick short floors to grid", "SHORT", 100.001, 0.0025, 100.0},
		{"non-decimal tick long ceils to grid", "LONG", 100.001, 0.0025, 100.0025},
		{"unknown side uses nearest tick", "BOTH", 100.001, 0.01, 100.0},
		{"invalid tick returns original", "SHORT", 1480.0067, 0, 1480.0067},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AlignStopPrice(tt.side, tt.price, tt.tick)
			if abs(got-tt.want) > 1e-9 {
				t.Fatalf("AlignStopPrice() = %.10f, want %.10f", got, tt.want)
			}
		})
	}
}

func TestFormatTickPrice(t *testing.T) {
	if got := FormatTickPrice(1480.0, 0.01); got != "1480.00" {
		t.Fatalf("FormatTickPrice(0.01) = %q, want 1480.00", got)
	}
	if got := FormatTickPrice(100.0025, 0.0025); got != "100.0025" {
		t.Fatalf("FormatTickPrice(0.0025) = %q, want 100.0025", got)
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
