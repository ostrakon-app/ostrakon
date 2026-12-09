package telemetry

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Closed value sets of the auth metrics. A value outside a set is folded into
// the "error" bucket by the Record* functions, so a label can never grow beyond
// them.
const (
	// Login results.
	LoginOK             = "ok"
	LoginBadCredentials = "bad_credentials"
	LoginError          = "error"

	// Register results.
	RegisterOK    = "ok"
	RegisterError = "error"

	// Refresh results.
	RefreshOK      = "ok"
	RefreshInvalid = "invalid" // unknown, revoked or session-revoked token
	RefreshExpired = "expired"
	RefreshReuse   = "reuse" // a rotated token replayed outside the grace window
	RefreshError   = "error"
)

var (
	authLogins = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ostrakon_auth_login_total",
			Help: "Login attempts by result (ok, bad_credentials, error)",
		},
		[]string{"result"},
	)

	authRegistrations = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ostrakon_auth_register_total",
			Help: "Account registrations by result (ok, error)",
		},
		[]string{"result"},
	)

	authRefreshes = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ostrakon_auth_refresh_total",
			Help: "Refresh token exchanges by result (ok, invalid, expired, reuse, error)",
		},
		[]string{"result"},
	)

	authPasswordChanges = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "ostrakon_auth_password_changes_total",
			Help: "Total number of password changes",
		},
	)

	authLogoutAll = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "ostrakon_auth_logout_all_total",
			Help: "Total number of logout-all requests",
		},
	)

	authAccountsDeleted = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "ostrakon_auth_account_deleted_total",
			Help: "Total number of account deletions accepted (the purge itself runs asynchronously)",
		},
	)
)

// RecordLogin counts a login by result (Login* constants).
func RecordLogin(result string) {
	switch result {
	case LoginOK, LoginBadCredentials:
	default:
		result = LoginError
	}
	authLogins.WithLabelValues(result).Inc()
}

// RecordRegister counts a registration by result (Register* constants).
func RecordRegister(result string) {
	if result != RegisterOK {
		result = RegisterError
	}
	authRegistrations.WithLabelValues(result).Inc()
}

// RecordRefresh counts a refresh token exchange by result (Refresh* constants).
func RecordRefresh(result string) {
	switch result {
	case RefreshOK, RefreshInvalid, RefreshExpired, RefreshReuse:
	default:
		result = RefreshError
	}
	authRefreshes.WithLabelValues(result).Inc()
}

// RecordPasswordChange counts a committed password change.
func RecordPasswordChange() {
	authPasswordChanges.Inc()
}

// RecordLogoutAll counts a committed logout-all.
func RecordLogoutAll() {
	authLogoutAll.Inc()
}

// RecordAccountDeleted counts an accepted account deletion.
func RecordAccountDeleted() {
	authAccountsDeleted.Inc()
}
