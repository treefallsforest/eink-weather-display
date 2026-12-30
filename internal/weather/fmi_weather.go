package weather

import (
	"context"
	"encoding/xml"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"time"
)

var fmiHTTPClient = &http.Client{Timeout: 15 * time.Second}

type wfsFeatureCollection struct {
	Members []wfsMember `xml:"member"`
}

type wfsMember struct {
	Elem bsWfsElement `xml:"BsWfsElement"`
}

type bsWfsElement struct {
	Time           string `xml:"Time"`
	ParameterName  string `xml:"ParameterName"`
	ParameterValue string `xml:"ParameterValue"`
}

// FetchFMI fetches real-time observations from the nearest FMI station (e.g. Helsinki Kaisaniemi),
// meteorologist-edited 15-min and hourly forecasts for (lat, lon), and HARMONIE wind gusts.
func FetchFMI(ctx context.Context, lat, lon float64, stationID string, loc *time.Location) (*Forecast, error) {
	now := time.Now().In(loc)
	nowUTC := now.UTC()

	// Fetch all 4 FMI WFS queries in parallel to minimize Wi-Fi radio on-time!
	obsStart := nowUTC.Add(-50 * time.Minute).Format("2006-01-02T15:04:05Z")
	start15 := nowUTC.Truncate(15 * time.Minute)
	end15 := start15.Add(2 * time.Hour)
	startH := nowUTC.Truncate(time.Hour)
	endH := startH.Add(24 * time.Hour)

	var (
		obsData, fc15Data, gust15Data, fcHourlyData map[time.Time]map[string]float64
		obsErr, err15, errH                         error
		wg                                          sync.WaitGroup
	)
	wg.Add(4)

	go func() {
		defer wg.Done()
		obsData, obsErr = fetchWFS(ctx, "fmi::observations::weather::simple", url.Values{
			"fmisid":     {stationID},
			"parameters": {"t2m,td,ws_10min,wg_10min,wd_10min,ri_10min,rh,snow_aws"},
			"starttime":  {obsStart},
			"timestep":   {"10"},
		})
	}()

	go func() {
		defer wg.Done()
		fc15Data, err15 = fetchWFS(ctx, "fmi::forecast::edited::weather::scandinavia::point::simple", url.Values{
			"latlon":     {fmt.Sprintf("%.4f,%.4f", lat, lon)},
			"parameters": {"Temperature,Precipitation1h,PoP,WindSpeedMS,WindDirection,WeatherSymbol3"},
			"starttime":  {start15.Format("2006-01-02T15:04:05Z")},
			"endtime":    {end15.Format("2006-01-02T15:04:05Z")},
			"timestep":   {"15"},
		})
	}()

	go func() {
		defer wg.Done()
		gust15Data, _ = fetchWFS(ctx, "fmi::forecast::harmonie::surface::point::simple", url.Values{
			"latlon":     {fmt.Sprintf("%.4f,%.4f", lat, lon)},
			"parameters": {"WindGust"},
			"starttime":  {start15.Format("2006-01-02T15:04:05Z")},
			"endtime":    {end15.Format("2006-01-02T15:04:05Z")},
			"timestep":   {"15"},
		})
	}()

	go func() {
		defer wg.Done()
		fcHourlyData, errH = fetchWFS(ctx, "fmi::forecast::edited::weather::scandinavia::point::simple", url.Values{
			"latlon":     {fmt.Sprintf("%.4f,%.4f", lat, lon)},
			"parameters": {"Temperature,Precipitation1h,PoP,WindSpeedMS,WeatherSymbol3"},
			"starttime":  {startH.Format("2006-01-02T15:04:05Z")},
			"endtime":    {endH.Format("2006-01-02T15:04:05Z")},
			"timestep":   {"60"},
		})
	}()

	wg.Wait()
	if err15 != nil {
		return nil, fmt.Errorf("fmi 15-min forecast: %w", err15)
	}
	if errH != nil {
		return nil, fmt.Errorf("fmi hourly forecast: %w", errH)
	}

	fc := &Forecast{FetchedAt: now}

	// Build 15-min series (next 6 slots)
	times15 := sortedTimes(fc15Data)
	for _, t := range times15 {
		if len(fc.Next15Min) >= 6 {
			break
		}
		localT := t.In(loc)
		if localT.Before(now.Add(-14 * time.Minute)) {
			continue
		}
		vals := fc15Data[t]
		ws := vals["WindSpeedMS"]
		gust := ws * 1.4
		if gVals, ok := gust15Data[t]; ok {
			if g, okG := gVals["WindGust"]; okG && !math.IsNaN(g) {
				gust = g
			}
		}
		fc.Next15Min = append(fc.Next15Min, QuarterHourPoint{
			Time:          localT,
			TempC:         vals["Temperature"],
			Precipitation: vals["Precipitation1h"], // mm/h rate from FMI
			WeatherCode:   fmiSymbolToWMO(int(math.Round(vals["WeatherSymbol3"]))),
			WindSpeedMS:   ws,
			WindGustsMS:   gust,
		})
	}

	// Build 12-hour series + today's min/max
	timesH := sortedTimes(fcHourlyData)
	hourFloor := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), 0, 0, 0, loc)
	minT, maxT := math.Inf(1), math.Inf(-1)
	for _, t := range timesH {
		localT := t.In(loc)
		vals := fcHourlyData[t]
		temp := vals["Temperature"]
		if !math.IsNaN(temp) {
			if temp < minT {
				minT = temp
			}
			if temp > maxT {
				maxT = temp
			}
		}
		if localT.Before(hourFloor) || len(fc.NextHours) >= 12 {
			continue
		}
		fc.NextHours = append(fc.NextHours, HourlyPoint{
			Time:          localT,
			TempC:         temp,
			PrecipProb:    int(math.Round(vals["PoP"])),
			Precipitation: vals["Precipitation1h"],
			WeatherCode:   fmiSymbolToWMO(int(math.Round(vals["WeatherSymbol3"]))),
			WindSpeedMS:   vals["WindSpeedMS"],
		})
	}

	// Populate CurrentWeather from Kaisaniemi observations (scanning backwards for latest non-NaN per sensor)
	if obsErr == nil && len(obsData) > 0 {
		obsTimes := sortedTimes(obsData)
		latestVal := func(param string, fallback float64) (float64, time.Time) {
			for i := len(obsTimes) - 1; i >= 0; i-- {
				t := obsTimes[i]
				if v, ok := obsData[t][param]; ok && !math.IsNaN(v) {
					return v, t
				}
			}
			return fallback, obsTimes[len(obsTimes)-1]
		}

		fallbackTemp := 0.0
		if len(fc.Next15Min) > 0 {
			fallbackTemp = fc.Next15Min[0].TempC
		}
		t2m, obsT := latestVal("t2m", fallbackTemp)
		td, _ := latestVal("td", t2m-2)
		ws, _ := latestVal("ws_10min", 0)
		wg, _ := latestVal("wg_10min", ws)
		wd, _ := latestVal("wd_10min", 0)
		ri, _ := latestVal("ri_10min", 0)
		rh, _ := latestVal("rh", 80)
		snow, _ := latestVal("snow_aws", 0)
		if snow < 0 {
			snow = 0
		}

		// Weather symbol from first forecast slot (observations don't have WeatherSymbol3)
		wmoCode := 3
		if len(fc.Next15Min) > 0 {
			wmoCode = fc.Next15Min[0].WeatherCode
		}
		if ri >= 0.2 && wmoCode < 50 {
			wmoCode = 61
		}

		fc.Current = CurrentWeather{
			Time:          obsT.In(loc),
			TempC:         t2m,
			FeelsLikeC:    fmiFeelsLike(t2m, ws, rh),
			DewPointC:     td,
			Humidity:      rh,
			SnowDepthCM:   snow,
			Precipitation: ri,
			WeatherCode:   wmoCode,
			WindSpeedMS:   ws,
			WindGustsMS:   wg,
			WindDirDeg:    wd,
		}
		if t2m < minT {
			minT = t2m
		}
		if t2m > maxT {
			maxT = t2m
		}
	} else if len(fc.Next15Min) > 0 {
		p := fc.Next15Min[0]
		fc.Current = CurrentWeather{
			Time:          p.Time,
			TempC:         p.TempC,
			FeelsLikeC:    fmiFeelsLike(p.TempC, p.WindSpeedMS, 80),
			Precipitation: p.Precipitation,
			WeatherCode:   p.WeatherCode,
			WindSpeedMS:   p.WindSpeedMS,
			WindGustsMS:   p.WindGustsMS,
		}
	}

	if math.IsInf(minT, 0) {
		minT = fc.Current.TempC
	}
	if math.IsInf(maxT, 0) {
		maxT = fc.Current.TempC
	}
	sunrise, sunset := calcSunTimes(now, lat, lon, loc)
	fc.Today = DailySummary{
		TempMin: minT,
		TempMax: maxT,
		Sunrise: sunrise,
		Sunset:  sunset,
	}

	return fc, nil
}

func fetchWFS(ctx context.Context, storedQuery string, extra url.Values) (map[time.Time]map[string]float64, error) {
	q := url.Values{
		"service":        {"WFS"},
		"version":        {"2.0.0"},
		"request":        {"getFeature"},
		"storedquery_id": {storedQuery},
	}
	for k, v := range extra {
		q[k] = v
	}
	endpoint := "https://opendata.fmi.fi/wfs?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := fmiHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("FMI WFS HTTP %d", resp.StatusCode)
	}

	var col wfsFeatureCollection
	if err := xml.NewDecoder(resp.Body).Decode(&col); err != nil {
		return nil, err
	}

	result := make(map[time.Time]map[string]float64)
	for _, m := range col.Members {
		t, err := time.Parse(time.RFC3339, m.Elem.Time)
		if err != nil {
			continue
		}
		v, err := strconv.ParseFloat(m.Elem.ParameterValue, 64)
		if err != nil {
			v = math.NaN()
		}
		if _, ok := result[t]; !ok {
			result[t] = make(map[string]float64)
		}
		result[t][m.Elem.ParameterName] = v
	}
	return result, nil
}

func sortedTimes(m map[time.Time]map[string]float64) []time.Time {
	ts := make([]time.Time, 0, len(m))
	for t := range m {
		ts = append(ts, t)
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].Before(ts[j]) })
	return ts
}

// fmiSymbolToWMO maps FMI WeatherSymbol3 codes to WMO codes used by DescriptionFI and IconForWMO.
func fmiSymbolToWMO(sym int) int {
	switch sym {
	case 1:
		return 0 // Selkeää
	case 2:
		return 2 // Puolipilvistä
	case 3:
		return 3 // Pilvistä
	case 21:
		return 80 // Heikkoja sadekuuroja
	case 22:
		return 81 // Sadekuuroja
	case 23:
		return 82 // Voimakkaita sadekuuroja
	case 31:
		return 61 // Heikkoa sadetta
	case 32:
		return 63 // Sadetta
	case 33:
		return 65 // Voimakasta sadetta
	case 41, 42:
		return 85 // Lumikuuroja
	case 43:
		return 86 // Voimakkaita lumikuuroja
	case 51:
		return 71 // Heikkoa lumisadetta
	case 52:
		return 73 // Lumisadetta
	case 53:
		return 75 // Voimakasta lumisadetta
	case 61, 62, 63:
		return 95 // Ukkosta
	case 64:
		return 99 // Voimakasta ukkosta
	case 71, 81:
		return 61 // Heikkoa räntää
	case 72, 82:
		return 63 // Räntäsadetta
	case 73, 83:
		return 65 // Voimakasta räntäsadetta
	case 91, 92:
		return 45 // Sumua / utua
	default:
		return 3
	}
}

// fmiFeelsLike computes apparent temperature (wind chill for cold, Steadman/FMI style).
func fmiFeelsLike(tempC, windMS, rh float64) float64 {
	if math.IsNaN(tempC) {
		return 0
	}
	if math.IsNaN(windMS) || windMS < 0 {
		windMS = 0
	}
	// FMI / Canadian wind chill adapted for <= 10°C
	if tempC <= 10.0 && windMS >= 1.3 {
		vKmh := windMS * 3.6
		return 13.12 + 0.6215*tempC - 11.37*math.Pow(vKmh, 0.16) + 0.3965*tempC*math.Pow(vKmh, 0.16)
	}
	// Australian apparent temp for mild/warm conditions
	e := (rh / 100.0) * 6.105 * math.Exp(17.27*tempC/(237.7+tempC))
	return tempC + 0.33*e - 0.70*windMS - 4.00
}

// calcSunTimes returns approximate local HH:MM sunrise and sunset using NOAA solar equations.
func calcSunTimes(day time.Time, lat, lon float64, loc *time.Location) (string, string) {
	yday := float64(day.YearDay())
	gamma := 2.0 * math.Pi / 365.0 * (yday - 1.0)
	eqTime := 229.18 * (0.000075 + 0.001868*math.Cos(gamma) - 0.032077*math.Sin(gamma) -
		0.014615*math.Cos(2*gamma) - 0.040849*math.Sin(2*gamma))
	decl := 0.006918 - 0.399912*math.Cos(gamma) + 0.070257*math.Sin(gamma) -
		0.006758*math.Cos(2*gamma) + 0.000907*math.Sin(2*gamma) -
		0.002697*math.Cos(3*gamma) + 0.00148*math.Sin(3*gamma)

	latRad := lat * math.Pi / 180.0
	zenithRad := 90.833 * math.Pi / 180.0
	cosHA := (math.Cos(zenithRad)/(math.Cos(latRad)*math.Cos(decl)) - math.Tan(latRad)*math.Tan(decl))
	if cosHA > 1 || cosHA < -1 {
		return "", ""
	}
	haDeg := math.Acos(cosHA) * 180.0 / math.Pi

	_, tzOffsetSec := day.In(loc).Zone()
	tzHours := float64(tzOffsetSec) / 3600.0

	sunriseMin := 720.0 - 4.0*(lon+haDeg) - eqTime + tzHours*60.0
	sunsetMin := 720.0 - 4.0*(lon-haDeg) - eqTime + tzHours*60.0

	formatMin := func(m float64) string {
		total := int(math.Round(m))
		for total < 0 {
			total += 1440
		}
		total %= 1440
		return fmt.Sprintf("%02d:%02d", total/60, total%60)
	}
	return formatMin(sunriseMin), formatMin(sunsetMin)
}
