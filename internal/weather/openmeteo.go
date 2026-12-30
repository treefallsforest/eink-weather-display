package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type CurrentWeather struct {
	Time          time.Time
	TempC         float64
	FeelsLikeC    float64
	DewPointC     float64
	Humidity      float64
	SnowDepthCM   float64
	Precipitation float64 // mm/h
	WeatherCode   int
	WindSpeedMS   float64
	WindGustsMS   float64
	WindDirDeg    float64
}

type QuarterHourPoint struct {
	Time          time.Time
	TempC         float64
	Precipitation float64 // mm per 15 min
	WeatherCode   int
	WindSpeedMS   float64
	WindGustsMS   float64
}

type HourlyPoint struct {
	Time          time.Time
	TempC         float64
	PrecipProb    int     // %
	Precipitation float64 // mm/h
	WeatherCode   int
	WindSpeedMS   float64
	WindGustsMS   float64
}

type DailySummary struct {
	TempMin float64
	TempMax float64
	Sunrise string
	Sunset  string
}

type Forecast struct {
	FetchedAt time.Time
	Current   CurrentWeather
	Next15Min []QuarterHourPoint // next 6 x 15 min (90 min)
	NextHours []HourlyPoint      // next 12 hours
	Today     DailySummary
}

type openMeteoResponse struct {
	Current struct {
		Time          string  `json:"time"`
		Temp          float64 `json:"temperature_2m"`
		Apparent      float64 `json:"apparent_temperature"`
		Precipitation float64 `json:"precipitation"`
		WeatherCode   int     `json:"weather_code"`
		WindSpeed     float64 `json:"wind_speed_10m"`
		WindGusts     float64 `json:"wind_gusts_10m"`
		WindDirection float64 `json:"wind_direction_10m"`
	} `json:"current"`
	Minutely15 struct {
		Time          []string  `json:"time"`
		Temp          []float64 `json:"temperature_2m"`
		Precipitation []float64 `json:"precipitation"`
		WeatherCode   []int     `json:"weather_code"`
		WindSpeed     []float64 `json:"wind_speed_10m"`
		WindGusts     []float64 `json:"wind_gusts_10m"`
	} `json:"minutely_15"`
	Hourly struct {
		Time          []string  `json:"time"`
		Temp          []float64 `json:"temperature_2m"`
		PrecipProb    []int     `json:"precipitation_probability"`
		Precipitation []float64 `json:"precipitation"`
		WeatherCode   []int     `json:"weather_code"`
		WindSpeed     []float64 `json:"wind_speed_10m"`
		WindGusts     []float64 `json:"wind_gusts_10m"`
	} `json:"hourly"`
	Daily struct {
		TempMax []float64 `json:"temperature_2m_max"`
		TempMin []float64 `json:"temperature_2m_min"`
		Sunrise []string  `json:"sunrise"`
		Sunset  []string  `json:"sunset"`
	} `json:"daily"`
}

func FetchOpenMeteo(ctx context.Context, lat, lon float64, loc *time.Location) (*Forecast, error) {
	q := url.Values{}
	q.Set("latitude", fmt.Sprintf("%.4f", lat))
	q.Set("longitude", fmt.Sprintf("%.4f", lon))
	q.Set("current", "temperature_2m,apparent_temperature,precipitation,weather_code,wind_speed_10m,wind_gusts_10m,wind_direction_10m")
	q.Set("minutely_15", "temperature_2m,precipitation,weather_code,wind_speed_10m,wind_gusts_10m")
	q.Set("hourly", "temperature_2m,precipitation_probability,precipitation,weather_code,wind_speed_10m,wind_gusts_10m")
	q.Set("daily", "temperature_2m_max,temperature_2m_min,sunrise,sunset")
	q.Set("wind_speed_unit", "ms")
	q.Set("timezone", loc.String())
	q.Set("forecast_days", "2")
	q.Set("forecast_minutely_15", "8")

	endpoint := "https://api.open-meteo.com/v1/forecast?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open-meteo HTTP %d", resp.StatusCode)
	}

	var raw openMeteoResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	parseTime := func(s string) time.Time {
		t, err := time.ParseInLocation("2006-01-02T15:04", s, loc)
		if err != nil {
			return time.Now().In(loc)
		}
		return t
	}

	now := time.Now().In(loc)
	fc := &Forecast{
		FetchedAt: now,
		Current: CurrentWeather{
			Time:          parseTime(raw.Current.Time),
			TempC:         raw.Current.Temp,
			FeelsLikeC:    raw.Current.Apparent,
			Precipitation: raw.Current.Precipitation,
			WeatherCode:   raw.Current.WeatherCode,
			WindSpeedMS:   raw.Current.WindSpeed,
			WindGustsMS:   raw.Current.WindGusts,
			WindDirDeg:    raw.Current.WindDirection,
		},
	}

	// Next 6 x 15-min slots (covers next 90 minutes cleanly, focusing on next hour)
	for i := 0; i < len(raw.Minutely15.Time) && len(fc.Next15Min) < 6; i++ {
		t := parseTime(raw.Minutely15.Time[i])
		// Keep current/upcoming slots (within -14 min of now)
		if t.Before(now.Add(-14 * time.Minute)) {
			continue
		}
		fc.Next15Min = append(fc.Next15Min, QuarterHourPoint{
			Time:          t,
			TempC:         safeFloat(raw.Minutely15.Temp, i),
			Precipitation: safeFloat(raw.Minutely15.Precipitation, i),
			WeatherCode:   safeInt(raw.Minutely15.WeatherCode, i),
			WindSpeedMS:   safeFloat(raw.Minutely15.WindSpeed, i),
			WindGustsMS:   safeFloat(raw.Minutely15.WindGusts, i),
		})
	}

	// Next 12 hourly slots starting from current hour
	hourFloor := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), 0, 0, 0, loc)
	for i := 0; i < len(raw.Hourly.Time) && len(fc.NextHours) < 12; i++ {
		t := parseTime(raw.Hourly.Time[i])
		if t.Before(hourFloor) {
			continue
		}
		fc.NextHours = append(fc.NextHours, HourlyPoint{
			Time:          t,
			TempC:         safeFloat(raw.Hourly.Temp, i),
			PrecipProb:    safeInt(raw.Hourly.PrecipProb, i),
			Precipitation: safeFloat(raw.Hourly.Precipitation, i),
			WeatherCode:   safeInt(raw.Hourly.WeatherCode, i),
			WindSpeedMS:   safeFloat(raw.Hourly.WindSpeed, i),
			WindGustsMS:   safeFloat(raw.Hourly.WindGusts, i),
		})
	}

	if len(raw.Daily.TempMin) > 0 && len(raw.Daily.TempMax) > 0 {
		fc.Today = DailySummary{
			TempMin: raw.Daily.TempMin[0],
			TempMax: raw.Daily.TempMax[0],
		}
		if len(raw.Daily.Sunrise) > 0 {
			fc.Today.Sunrise = extractHHMM(raw.Daily.Sunrise[0])
		}
		if len(raw.Daily.Sunset) > 0 {
			fc.Today.Sunset = extractHHMM(raw.Daily.Sunset[0])
		}
	}

	return fc, nil
}

func safeFloat(s []float64, i int) float64 {
	if i >= 0 && i < len(s) {
		return s[i]
	}
	return 0
}

func safeInt(s []int, i int) int {
	if i >= 0 && i < len(s) {
		return s[i]
	}
	return 0
}

func extractHHMM(iso string) string {
	if len(iso) >= 16 {
		return iso[11:16]
	}
	return iso
}
