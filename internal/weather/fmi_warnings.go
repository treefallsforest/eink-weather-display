package weather

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Warning struct {
	Event       string
	Severity    string // Moderate (Keltainen), Severe (Oranssi), Extreme (Punainen)
	Headline    string
	Description string
	Onset       time.Time
	Expires     time.Time
	AreaDesc    string
}

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title   string      `xml:"title"`
	Content atomContent `xml:"content"`
}

type atomContent struct {
	Alert capAlert `xml:"alert"`
}

type capAlert struct {
	Status  string    `xml:"status"`
	MsgType string    `xml:"msgType"`
	Infos   []capInfo `xml:"info"`
}

type capInfo struct {
	Language    string    `xml:"language"`
	Event       string    `xml:"event"`
	Severity    string    `xml:"severity"`
	Onset       string    `xml:"onset"`
	Expires     string    `xml:"expires"`
	Headline    string    `xml:"headline"`
	Description string    `xml:"description"`
	Areas       []capArea `xml:"area"`
}

type capArea struct {
	AreaDesc string   `xml:"areaDesc"`
	Polygons []string `xml:"polygon"`
}

// FetchFMIWarnings fetches active FMI CAP weather warnings for the given coordinates / area names
// that are active now or within the next 24 hours.
func FetchFMIWarnings(ctx context.Context, lat, lon float64, areaNames []string, loc *time.Location) ([]Warning, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://alerts.fmi.fi/cap/feed/atom_fi-FI.xml", nil)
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
		return nil, fmt.Errorf("fmi warnings HTTP %d", resp.StatusCode)
	}

	var feed atomFeed
	if err := xml.NewDecoder(resp.Body).Decode(&feed); err != nil {
		return nil, err
	}

	now := time.Now().In(loc)
	horizon := now.Add(24 * time.Hour)
	var out []Warning
	seen := make(map[string]bool)

	for _, entry := range feed.Entries {
		if strings.EqualFold(entry.Content.Alert.MsgType, "Cancel") {
			continue
		}
		for _, info := range entry.Content.Alert.Infos {
			if info.Language != "" && !strings.HasPrefix(strings.ToLower(info.Language), "fi") {
				continue
			}
			onset, _ := time.Parse(time.RFC3339, info.Onset)
			expires, _ := time.Parse(time.RFC3339, info.Expires)
			if !expires.IsZero() && expires.Before(now) {
				continue
			}
			if !onset.IsZero() && onset.After(horizon) {
				continue
			}

			matchedArea := matchWarningArea(info.Areas, lat, lon, areaNames)
			if matchedArea == "" {
				continue
			}

			hl := strings.TrimSpace(info.Headline)
			if hl == "" {
				hl = strings.TrimSpace(entry.Title)
			}
			if seen[hl] {
				continue
			}
			seen[hl] = true

			out = append(out, Warning{
				Event:       strings.TrimSpace(info.Event),
				Severity:    strings.TrimSpace(info.Severity),
				Headline:    hl,
				Description: strings.TrimSpace(info.Description),
				Onset:       onset.In(loc),
				Expires:     expires.In(loc),
				AreaDesc:    matchedArea,
			})
		}
	}

	return out, nil
}

func matchWarningArea(areas []capArea, lat, lon float64, areaNames []string) string {
	for _, a := range areas {
		descLower := strings.ToLower(a.AreaDesc)
		for _, target := range areaNames {
			if strings.Contains(descLower, strings.ToLower(target)) {
				return a.AreaDesc
			}
		}
		for _, poly := range a.Polygons {
			if pointInCAPPolygon(lat, lon, poly) {
				return a.AreaDesc
			}
		}
	}
	return ""
}

// pointInCAPPolygon checks ray-casting containment for CAP "lat,lon lat,lon ..." polygon strings.
func pointInCAPPolygon(lat, lon float64, polyStr string) bool {
	fields := strings.Fields(polyStr)
	if len(fields) < 3 {
		return false
	}
	type pt struct{ x, y float64 }
	pts := make([]pt, 0, len(fields))
	for _, f := range fields {
		parts := strings.Split(f, ",")
		if len(parts) != 2 {
			continue
		}
		pLat, err1 := strconv.ParseFloat(parts[0], 64)
		pLon, err2 := strconv.ParseFloat(parts[1], 64)
		if err1 != nil || err2 != nil {
			continue
		}
		pts = append(pts, pt{x: pLon, y: pLat})
	}
	if len(pts) < 3 {
		return false
	}
	inside := false
	j := len(pts) - 1
	for i := 0; i < len(pts); i++ {
		yi, yj := pts[i].y, pts[j].y
		xi, xj := pts[i].x, pts[j].x
		if ((yi > lat) != (yj > lat)) && (lon < (xj-xi)*(lat-yi)/(yj-yi)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}
