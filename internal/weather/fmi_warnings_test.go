package weather

import "testing"

func TestMatchWarningArea(t *testing.T) {
	targetAreas := []string{"Helsinki", "Uusimaa"}
	lat, lon := 60.1745, 24.9250

	if got := matchWarningArea([]capArea{{AreaDesc: "Uusimaa"}}, lat, lon, targetAreas); got != "Uusimaa" {
		t.Fatalf("expected Uusimaa to match, got %q", got)
	}
	if got := matchWarningArea([]capArea{{AreaDesc: "Pohjois-Lappi"}, {AreaDesc: "Kymenlaakso"}}, lat, lon, targetAreas); got != "" {
		t.Fatalf("expected distant areas not to match, got %q", got)
	}
	if got := matchWarningArea([]capArea{{AreaDesc: "Suomenlahden länsiosa"}}, lat, lon, targetAreas); got != "" {
		t.Fatalf("expected marine area not to match land targets, got %q", got)
	}
}

func TestPointInCAPPolygon(t *testing.T) {
	// Square around Helsinki (60.1..60.3 lat, 24.8..25.1 lon)
	poly := "60.1,24.8 60.1,25.1 60.3,25.1 60.3,24.8 60.1,24.8"
	if !pointInCAPPolygon(60.1745, 24.9250, poly) {
		t.Fatalf("expected Etu-Töölö coordinates to be inside Helsinki polygon")
	}
	if pointInCAPPolygon(65.0121, 25.4651, poly) {
		t.Fatalf("expected Oulu coordinates to be outside Helsinki polygon")
	}
}
