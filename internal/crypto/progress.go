package crypto

import "math"

// ProgressReportInterval is the percentage interval for progress logging
const ProgressReportInterval = 20

// NewProgressReporter adapts a percentage logger to the callback that
// EncryptFile and DecryptFile expect. They report a fraction from 0 to 1, up to
// once per chunk. The returned callback calls report with a whole percentage
// from 0 to 100, at most once for each ProgressReportInterval reached.
//
// The callback keeps state, so create a new one for each file.
func NewProgressReporter(report func(percent int)) func(fraction float64) {
	next := ProgressReportInterval
	return func(fraction float64) {
		// Round down, so that 100 is only reported once everything is processed.
		percent := int(math.Floor(min(fraction, 1) * 100))
		if percent < next {
			return
		}
		report(percent)
		next = (percent/ProgressReportInterval + 1) * ProgressReportInterval
	}
}
