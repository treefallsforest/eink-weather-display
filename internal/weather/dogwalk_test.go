package weather

import (
	"strings"
	"testing"
	"time"
)

func TestEvaluateDogWalk_CalmDry(t *testing.T) {
	now := time.Date(2027, 1, 2, 14, 0, 0, 0, time.UTC)
	fc := &Forecast{
		FetchedAt: now,
		Current: CurrentWeather{
			Time:        now,
			TempC:       8.0,
			FeelsLikeC:  7.0,
			Humidity:    65,
			WindSpeedMS: 3.0,
			WindGustsMS: 5.0,
			WeatherCode: 1,
		},
		Next15Min: []QuarterHourPoint{
			{Time: now, TempC: 8.0, Precipitation: 0, WindSpeedMS: 3.0, WindGustsMS: 5.0},
			{Time: now.Add(15 * time.Minute), TempC: 8.0, Precipitation: 0, WindSpeedMS: 3.0, WindGustsMS: 5.0},
		},
	}

	got := EvaluateDogWalk(fc, nil)
	if got.Level != LevelOK {
		t.Fatalf("expected LevelOK, got %v", got.Level)
	}
	if got.Rain.Level != LevelOK || got.Slippery.Level != LevelOK || got.Warnings.Level != LevelOK {
		t.Fatalf("expected all tiles OK, got rain=%v slip=%v warn=%v", got.Rain.Level, got.Slippery.Level, got.Warnings.Level)
	}
}

func TestEvaluateDogWalk_UpcomingWarningDoesNotTriggerSlipperyAlertNow(t *testing.T) {
	now := time.Date(2027, 1, 2, 14, 0, 0, 0, time.UTC)
	fc := &Forecast{
		FetchedAt: now,
		Current: CurrentWeather{
			Time:        now,
			TempC:       3.5,
			FeelsLikeC:  0.5,
			Humidity:    75,
			WindSpeedMS: 4.0,
			WindGustsMS: 7.0,
		},
	}
	warnings := []Warning{
		{
			Event:    "Liikennesää",
			Severity: "Moderate",
			Headline: "Keltainen liikennesää: Uusimaa, su 0.00 - 20.00",
			Onset:    now.Add(10 * time.Hour),
			Expires:  now.Add(30 * time.Hour),
		},
	}

	got := EvaluateDogWalk(fc, warnings)
	if got.Warnings.Level != LevelCaution {
		t.Fatalf("expected upcoming warning (>2h) to be LevelCaution, got %v", got.Warnings.Level)
	}
	if !strings.HasPrefix(got.Warnings.Value, "Tulossa:") {
		t.Fatalf("expected upcoming warning label to start with 'Tulossa:', got %q", got.Warnings.Value)
	}
	if got.Slippery.Level == LevelAlert {
		t.Fatalf("upcoming warning (>2h) must not trigger ERITTÄIN LIUKASTA right now")
	}
}

func TestEvaluateDogWalk_ActiveWarningTriggersAlert(t *testing.T) {
	now := time.Date(2027, 1, 2, 23, 0, 0, 0, time.UTC)
	fc := &Forecast{
		FetchedAt: now,
		Current: CurrentWeather{
			Time:        now,
			TempC:       0.5,
			FeelsLikeC:  -2.0,
			WindSpeedMS: 4.0,
			WindGustsMS: 7.0,
		},
	}
	warnings := []Warning{
		{
			Event:    "Liikennesää",
			Severity: "Moderate",
			Headline: "Keltainen liikennesää: Uusimaa",
			Onset:    now.Add(1 * time.Hour), // imminent (<= 2h)
			Expires:  now.Add(12 * time.Hour),
		},
	}

	got := EvaluateDogWalk(fc, warnings)
	if got.Warnings.Level != LevelAlert {
		t.Fatalf("expected imminent warning (<=2h) to be LevelAlert, got %v", got.Warnings.Level)
	}
	if got.Slippery.Level != LevelAlert {
		t.Fatalf("expected imminent traffic warning to trigger slippery LevelAlert, got %v", got.Slippery.Level)
	}
}
