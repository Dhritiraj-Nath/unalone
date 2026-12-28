package locations

import (
	"fmt"
	"math"
	"strings"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const (
	earthRadiusKm     = 6371.0
	metersPerDegLat   = 111320.0
	approxGridMeters  = 500.0
	approxLatStepDeg  = approxGridMeters / metersPerDegLat
	defaultAreaLabel  = "Nearby area"
	minCosLatClamp    = 0.01
	coordRoundFactor  = 1e6
)

// ValidateCoords verifies that longitude and latitude are finite WGS84 coordinates.
func ValidateCoords(lng, lat float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		return fmt.Errorf("%w: invalid latitude", domain.ErrValidation)
	}
	if math.IsNaN(lng) || math.IsInf(lng, 0) || lng < -180 || lng > 180 {
		return fmt.Errorf("%w: invalid longitude", domain.ErrValidation)
	}
	return nil
}

// ValidateGeoPoint checks that p is a valid GeoJSON Point ([lng, lat]).
func ValidateGeoPoint(p domain.GeoPoint) error {
	if p.Type != "" && p.Type != "Point" {
		return fmt.Errorf("%w: geo point type must be Point", domain.ErrValidation)
	}
	if len(p.Coordinates) != 2 {
		return fmt.Errorf("%w: geo point requires [lng, lat] coordinates", domain.ErrValidation)
	}
	return ValidateCoords(p.Coordinates[0], p.Coordinates[1])
}

// HaversineKm returns the great-circle distance in kilometers between two coordinates.
func HaversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	dLat := degToRad(lat2 - lat1)
	dLng := degToRad(lng2 - lng1)
	rLat1 := degToRad(lat1)
	rLat2 := degToRad(lat2)

	sinLat := math.Sin(dLat / 2)
	sinLng := math.Sin(dLng / 2)
	a := sinLat*sinLat + math.Cos(rLat1)*math.Cos(rLat2)*sinLng*sinLng
	if a > 1 {
		a = 1
	}
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}

// ApproximatePoint coarsens exact [lng, lat] coordinates onto a ~500m grid so
// public discovery responses never expose exact venue coordinates.
// Never log inputs to this function.
func ApproximatePoint(lng, lat float64) domain.GeoPoint {
	latCell := math.Floor(lat / approxLatStepDeg)
	approxLat := (latCell + 0.5) * approxLatStepDeg
	if approxLat > 90 {
		approxLat = 90
	} else if approxLat < -90 {
		approxLat = -90
	}

	cosLat := math.Abs(math.Cos(degToRad(approxLat)))
	if cosLat < minCosLatClamp {
		cosLat = minCosLatClamp
	}
	lngStepDeg := approxLatStepDeg / cosLat
	lngCell := math.Floor(lng / lngStepDeg)
	approxLng := (lngCell + 0.5) * lngStepDeg
	if approxLng > 180 {
		approxLng = 180
	} else if approxLng < -180 {
		approxLng = -180
	}

	return domain.GeoPoint{
		Type:        "Point",
		Coordinates: []float64{roundCoord(approxLng), roundCoord(approxLat)},
	}
}

// BuildApproxLocation validates an exact GeoJSON Point and returns a privacy-safe
// ApproxLocation safe for public discovery responses.
func BuildApproxLocation(areaLabel string, exact domain.GeoPoint) (domain.ApproxLocation, error) {
	if err := ValidateGeoPoint(exact); err != nil {
		return domain.ApproxLocation{}, err
	}
	label := strings.TrimSpace(areaLabel)
	if label == "" {
		label = defaultAreaLabel
	}
	return domain.ApproxLocation{
		AreaLabel: label,
		Point:     ApproximatePoint(exact.Coordinates[0], exact.Coordinates[1]),
	}, nil
}

// NormalizeRadiusKm validates a discovery radius, substituting defaultKm when radiusKm == 0.
func NormalizeRadiusKm(radiusKm, defaultKm, maxKm float64) (float64, error) {
	if math.IsNaN(radiusKm) || math.IsInf(radiusKm, 0) {
		return 0, fmt.Errorf("%w: invalid radius_km", domain.ErrValidation)
	}
	if radiusKm == 0 {
		return defaultKm, nil
	}
	if radiusKm < 0 {
		return 0, fmt.Errorf("%w: radius_km must be positive", domain.ErrValidation)
	}
	if maxKm > 0 && radiusKm > maxKm {
		return maxKm, nil
	}
	return radiusKm, nil
}

func degToRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}

func roundCoord(v float64) float64 {
	return math.Round(v*coordRoundFactor) / coordRoundFactor
}
