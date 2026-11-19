// Package geoip resolves an IP address to country/city coordinates using a
// MaxMind GeoLite2 database. Lookups are best-effort: any failure (disabled
// resolver, missing database, unknown IP) yields an empty Info so ingestion
// never breaks on geo enrichment.
package geoip

import (
	"fmt"
	"net"

	"github.com/oschwald/maxminddb-golang"

	"github.com/hokanosekai/becounted/api/internal/telemetry"
)

// Info is the geo information resolved for a single IP address.
// Latitude/Longitude are nil when the database has no location for the IP
// (unknown city, or a country-only database), so callers can distinguish
// "no coordinates" from a legitimate 0,0.
type Info struct {
	CountryCode string
	City        string
	Latitude    *float64
	Longitude   *float64
}

// Found reports whether the lookup produced any usable geo information.
func (i Info) Found() bool {
	return i.CountryCode != "" || i.City != ""
}

// Resolver wraps a MaxMind database reader. A nil *Resolver is valid and
// returns empty Info on every lookup (fail-open).
type Resolver struct {
	db *maxminddb.Reader
}

// cityRecord mirrors the subset of the GeoLite2 City schema we consume.
type cityRecord struct {
	Country struct {
		ISOCode string `maxminddb:"iso_code"`
	} `maxminddb:"country"`
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
	Location struct {
		Latitude  *float64 `maxminddb:"latitude"`
		Longitude *float64 `maxminddb:"longitude"`
	} `maxminddb:"location"`
}

// NewResolver opens the GeoLite2 database when enrichment is enabled.
// It returns (nil, nil) when disabled, and an error when enabled but the
// database cannot be opened. Callers should log the error and continue with a
// nil resolver rather than aborting startup.
func NewResolver(enabled bool, databasePath string) (*Resolver, error) {
	if !enabled {
		return nil, nil
	}
	if databasePath == "" {
		return nil, fmt.Errorf("geoip: enabled but database path is empty")
	}

	db, err := maxminddb.Open(databasePath)
	if err != nil {
		return nil, fmt.Errorf("geoip: open database %q: %w", databasePath, err)
	}

	return &Resolver{db: db}, nil
}

// parseIP parses an IP string, returning nil when it is not a valid address.
func parseIP(ip string) net.IP {
	return net.ParseIP(ip)
}

// Lookup resolves an IP string to geo information. It never returns an error:
// unparseable IPs, unknown addresses and lookup failures all yield Info{}.
// The underlying reader is safe for concurrent use.
func (r *Resolver) Lookup(ip string) Info {
	if r == nil || r.db == nil {
		return Info{}
	}

	parsed := parseIP(ip)
	if parsed == nil {
		telemetry.RecordGeoIPLookup(telemetry.GeoIPError)
		return Info{}
	}

	var record cityRecord
	if err := r.db.Lookup(parsed, &record); err != nil {
		telemetry.RecordGeoIPLookup(telemetry.GeoIPError)
		return Info{}
	}

	info := Info{
		CountryCode: record.Country.ISOCode,
		City:        record.City.Names["en"],
	}
	// Coordinates are optional in the City schema: only carry them when the
	// record actually has a location. A country-only database, or a city
	// record without a location, leaves both nil instead of writing (0, 0).
	if record.Location.Latitude != nil && record.Location.Longitude != nil {
		info.Latitude = record.Location.Latitude
		info.Longitude = record.Location.Longitude
	}

	if info.Found() {
		telemetry.RecordGeoIPLookup(telemetry.GeoIPHit)
	} else {
		telemetry.RecordGeoIPLookup(telemetry.GeoIPMiss)
	}

	return info
}

// Close releases the database reader. Safe on a nil resolver.
func (r *Resolver) Close() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}
