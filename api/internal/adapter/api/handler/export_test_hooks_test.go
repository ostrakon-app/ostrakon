package handler

import "time"

// SetExportWriteTimeout overrides the export watchdog for tests and returns a restore func.
func SetExportWriteTimeout(d time.Duration) func() {
	old := exportWriteTimeout
	exportWriteTimeout = d
	return func() { exportWriteTimeout = old }
}
