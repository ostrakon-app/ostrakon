// Package devseed builds fake geolocated events for local development.
// It is only used by the `seed geo` CLI command, never by the HTTP API.
package devseed

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"time"
)

// EnvName must be set to EnvDev for the seed to run. docker-compose.dev.yml sets
// it. It is read through config.Getenv, so the deprecated BECOUNTED_ENV works too.
const (
	EnvName = "ENV"
	EnvVar  = "OSTRAKON_" + EnvName
	EnvDev  = "dev"
)

// ErrNotDev is returned when the seed is attempted outside the dev environment.
var ErrNotDev = errors.New("seed geo is dev-only: set " + EnvVar + "=" + EnvDev)

// CheckDev refuses to run unless OSTRAKON_ENV=dev.
func CheckDev(getenv func(string) string) error {
	if getenv(EnvName) != EnvDev {
		return ErrNotDev
	}
	return nil
}

// City is a hardcoded city with its country and coordinates.
type City struct {
	Country string // ISO 3166-1 alpha-2, uppercase
	Name    string
	Lat     float64
	Lon     float64
	Weight  int // relative weight, uneven on purpose to show a gradient
}

// Cities spans 30 countries and 50 cities.
var Cities = []City{
	{"FR", "Paris", 48.8566, 2.3522, 100},
	{"FR", "Lyon", 45.7640, 4.8357, 40},
	{"FR", "Rennes", 48.1173, -1.6778, 30},
	{"FR", "Marseille", 43.2965, 5.3698, 25},
	{"US", "New York", 40.7128, -74.0060, 80},
	{"US", "San Francisco", 37.7749, -122.4194, 60},
	{"US", "Austin", 30.2672, -97.7431, 20},
	{"GB", "London", 51.5074, -0.1278, 70},
	{"GB", "Manchester", 53.4808, -2.2426, 15},
	{"DE", "Berlin", 52.5200, 13.4050, 55},
	{"DE", "Munich", 48.1351, 11.5820, 30},
	{"ES", "Madrid", 40.4168, -3.7038, 30},
	{"ES", "Barcelona", 41.3874, 2.1686, 25},
	{"IT", "Rome", 41.9028, 12.4964, 22},
	{"IT", "Milan", 45.4642, 9.1900, 20},
	{"NL", "Amsterdam", 52.3676, 4.9041, 28},
	{"BE", "Brussels", 50.8503, 4.3517, 14},
	{"CH", "Zurich", 47.3769, 8.5417, 12},
	{"SE", "Stockholm", 59.3293, 18.0686, 10},
	{"PL", "Warsaw", 52.2297, 21.0122, 9},
	{"PT", "Lisbon", 38.7223, -9.1393, 9},
	{"CA", "Toronto", 43.6532, -79.3832, 30},
	{"CA", "Montreal", 45.5017, -73.5673, 18},
	{"BR", "Sao Paulo", -23.5505, -46.6333, 26},
	{"BR", "Rio de Janeiro", -22.9068, -43.1729, 12},
	{"MX", "Mexico City", 19.4326, -99.1332, 14},
	{"AR", "Buenos Aires", -34.6037, -58.3816, 8},
	{"JP", "Tokyo", 35.6762, 139.6503, 45},
	{"JP", "Osaka", 34.6937, 135.5023, 12},
	{"KR", "Seoul", 37.5665, 126.9780, 20},
	{"CN", "Shanghai", 31.2304, 121.4737, 18},
	{"CN", "Beijing", 39.9042, 116.4074, 14},
	{"IN", "Mumbai", 19.0760, 72.8777, 22},
	{"IN", "Bangalore", 12.9716, 77.5946, 16},
	{"SG", "Singapore", 1.3521, 103.8198, 16},
	{"AU", "Sydney", -33.8688, 151.2093, 20},
	{"AU", "Melbourne", -37.8136, 144.9631, 10},
	{"NZ", "Auckland", -36.8509, 174.7645, 4},
	{"ZA", "Cape Town", -33.9249, 18.4241, 6},
	{"NG", "Lagos", 6.5244, 3.3792, 5},
	{"EG", "Cairo", 30.0444, 31.2357, 5},
	{"KE", "Nairobi", -1.2921, 36.8219, 3},
	{"MA", "Casablanca", 33.5731, -7.5898, 6},
	{"TR", "Istanbul", 41.0082, 28.9784, 11},
	{"AE", "Dubai", 25.2048, 55.2708, 8},
	{"IL", "Tel Aviv", 32.0853, 34.7818, 6},
	{"RU", "Moscow", 55.7558, 37.6173, 7},
	{"UA", "Kyiv", 50.4501, 30.5234, 5},
	{"ID", "Jakarta", -6.2088, 106.8456, 7},
	{"TH", "Bangkok", 13.7563, 100.5018, 6},
}

// Validate checks the city table is internally consistent.
func Validate(cities []City) error {
	seen := map[string]bool{}
	for _, c := range cities {
		if len(c.Country) != 2 || c.Country != upper(c.Country) {
			return fmt.Errorf("%s: country %q is not uppercase ISO2", c.Name, c.Country)
		}
		if c.Name == "" {
			return fmt.Errorf("empty city name in %s", c.Country)
		}
		if c.Lat < -90 || c.Lat > 90 || c.Lon < -180 || c.Lon > 180 {
			return fmt.Errorf("%s: coordinates out of range", c.Name)
		}
		if c.Weight <= 0 {
			return fmt.Errorf("%s: weight must be positive", c.Name)
		}
		key := c.Country + "/" + c.Name
		if seen[key] {
			return fmt.Errorf("duplicate city %s", key)
		}
		seen[key] = true
	}
	return nil
}

func upper(s string) string {
	b := []byte(s)
	for i, ch := range b {
		if ch >= 'a' && ch <= 'z' {
			b[i] = ch - 32
		}
	}
	return string(b)
}

// PickCity draws a city proportionally to its weight.
func PickCity(rng *rand.Rand, cities []City) City {
	total := 0
	for _, c := range cities {
		total += c.Weight
	}
	n := rng.Intn(total)
	for _, c := range cities {
		if n < c.Weight {
			return c
		}
		n -= c.Weight
	}
	return cities[len(cities)-1]
}

// Event is one seeded event: timestamp plus metadata JSON, written the same
// way the ingest path writes GeoIP enrichment.
type Event struct {
	Time     time.Time
	Metadata json.RawMessage
}

// Generate builds n events with weighted cities and timestamps uniformly
// spread over the `days` days before now. Lat/lon get a small jitter (<0.05 deg).
func Generate(rng *rand.Rand, n, days int, now time.Time, cities []City) ([]Event, error) {
	if n <= 0 {
		return nil, errors.New("count must be positive")
	}
	if days <= 0 {
		return nil, errors.New("days must be positive")
	}
	window := time.Duration(days) * 24 * time.Hour
	events := make([]Event, 0, n)
	for i := 0; i < n; i++ {
		c := PickCity(rng, cities)
		meta, err := json.Marshal(map[string]any{
			"_geo_country": c.Country,
			"_geo_city":    c.Name,
			"_geo_lat":     c.Lat + (rng.Float64()-0.5)*0.1,
			"_geo_lon":     c.Lon + (rng.Float64()-0.5)*0.1,
			"seed":         "geo",
		})
		if err != nil {
			return nil, fmt.Errorf("devseed.Generate: %w", err)
		}
		events = append(events, Event{
			Time:     now.Add(-time.Duration(rng.Int63n(int64(window)))),
			Metadata: meta,
		})
	}
	return events, nil
}
