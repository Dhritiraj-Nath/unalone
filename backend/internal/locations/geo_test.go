package locations

import (
	"errors"
	"math"
	"testing"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

func TestHaversineKm(t *testing.T) {
	if got := HaversineKm(40.7128, -74.0060, 40.7128, -74.0060); got != 0 {
		t.Fatalf("expected 0 km for identical points, got %f", got)
	}

	// ~1 degree latitude is ~111.19 km.
	got := HaversineKm(0, 0, 1, 0)
	if math.Abs(got-111.19) > 0.5 {
		t.Fatalf("expected ~111.19 km for 1 deg lat, got %f", got)
	}
}

func TestApproximatePoint(t *testing.T) {
	exactLng, exactLat := -73.985428, 40.748817
	approx := ApproximatePoint(exactLng, exactLat)

	if approx.Type != "Point" {
		t.Fatalf("expected GeoJSON Point, got %q", approx.Type)
	}
	if len(approx.Coordinates) != 2 {
		t.Fatalf("expected 2 coordinates, got %d", len(approx.Coordinates))
	}

	// Deterministic.
	approx2 := ApproximatePoint(exactLng, exactLat)
	if approx.Coordinates[0] != approx2.Coordinates[0] || approx.Coordinates[1] != approx2.Coordinates[1] {
		t.Fatalf("expected deterministic output, got %v vs %v", approx.Coordinates, approx2.Coordinates)
	}

	// Must remain within the ~500m grid cell (max diagonal from center <= ~0.36 km).
	dist := HaversineKm(exactLat, exactLng, approx.Coordinates[1], approx.Coordinates[0])
	if dist > 0.5 {
		t.Fatalf("approximate point too far from exact point: %f km", dist)
	}

	// Must coarsen exact coordinates rather than returning them verbatim.
	if approx.Coordinates[0] == exactLng && approx.Coordinates[1] == exactLat {
		t.Fatalf("expected coarsened coordinates, got exact input")
	}

	// Two points a few meters apart should land in the same approximate cell.
	nearby := ApproximatePoint(exactLng+0.0001, exactLat+0.0001)
	if approx.Coordinates[0] != nearby.Coordinates[0] || approx.Coordinates[1] != nearby.Coordinates[1] {
		t.Fatalf("expected nearby points to snap to same cell, got %v and %v", approx.Coordinates, nearby.Coordinates)
	}
}

func TestValidateCoordsAndGeoPoint(t *testing.T) {
	cases := []struct {
		name    string
		lng     float64
		lat     float64
		wantErr bool
	}{
		{"valid", -73.98, 40.74, false},
		{"lat too high", 0, 91, true},
		{"lat too low", 0, -91, true},
		{"lng too high", 181, 0, true},
		{"lng too low", -181, 0, true},
		{"nan lat", 0, math.NaN(), true},
		{"inf lng", math.Inf(1), 0, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateCoords(tc.lng, tc.lat)
			if tc.wantErr && !errors.Is(err, domain.ErrValidation) {
				t.Fatalf("expected ErrValidation, got %v", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	if err := ValidateGeoPoint(domain.GeoPoint{Type: "Polygon", Coordinates: []float64{0, 0}}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for non-Point type, got %v", err)
	}
	if err := ValidateGeoPoint(domain.GeoPoint{Type: "Point", Coordinates: []float64{0}}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for wrong coordinate length, got %v", err)
	}
}
