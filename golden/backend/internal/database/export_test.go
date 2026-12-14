package database

// RecordFailure feeds b one call result, for tests outside the package.
func RecordFailure(b *Breaker, err error) { b.record(err) }
