package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewProgressReporter(t *testing.T) {
	perChunk := func(chunks int) []float64 {
		fractions := make([]float64, 0, chunks+1)
		for i := 1; i <= chunks; i++ {
			fractions = append(fractions, float64(i)/float64(chunks))
		}
		return append(fractions, 1.0) // go-fileencrypt reports completion separately
	}

	tests := []struct {
		name      string
		fractions []float64
		want      []int
	}{
		{"many chunks", perChunk(1000), []int{20, 40, 60, 80, 100}},
		{"one chunk per interval", perChunk(5), []int{20, 40, 60, 80, 100}},
		{"chunks larger than the interval", perChunk(3), []int{33, 66, 100}},
		{"single chunk", perChunk(1), []int{100}},
		{"empty file", []float64{1.0}, []int{100}},
		{"almost complete is not 100", []float64{0.999}, []int{99}},
		{"never above 100", []float64{1.5}, []int{100}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []int
			callback := NewProgressReporter(func(percent int) { got = append(got, percent) })
			for _, f := range tt.fractions {
				callback(f)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}
