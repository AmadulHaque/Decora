package ledger

import "time"

// SetNowFunc replaces the clock for tests and returns a restore function.
func SetNowFunc(fn func() time.Time) func() {
	previous := nowFunc
	nowFunc = fn
	return func() { nowFunc = previous }
}
