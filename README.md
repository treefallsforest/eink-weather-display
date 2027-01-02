# e-Ink Weather Display

A standalone Go weather dashboard for ARMv7 Linux e-Ink displays. It fetches real-time observations, forecasts, and official weather warnings directly from the **Finnish Meteorological Institute (FMI)** open data API—without requiring an external server or API keys—and renders a high-contrast, distance-readable dashboard straight to the e-Ink framebuffer.

> **Language note:** The on-screen UI, weather descriptions, and alerts are currently in **Finnish**. To translate the display into another language, edit the text labels in `internal/render/landscape.go`, `internal/render/dashboard.go`, `internal/weather/dogwalk.go`, and `internal/weather/wmo.go`. FMI CAP warnings also provide `atom_en-GB.xml` and `atom_sv-FI.xml`, and an Open-Meteo client (`internal/weather/openmeteo.go`) is included for locations outside Finland.

![e-Ink Weather Display](docs/screenshot.png?v=6)

---

## Features

- **Next-Hour Outdoor / Dog-Walk Overview (`KOIRALENKKISÄÄ (1 H)`):** A full-width, distance-readable 2×2 glance panel where fonts automatically scale and wrap to maximize legibility:
  - **Rain (next 1 h):** Dry / light rain / rain (mm/h) plus expected start time.
  - **Slipperiness / Road Risk:** Combines FMI pedestrian/traffic weather warnings, freezing rain detection, near-0 °C wet/humid conditions, and snow depth.
  - **Temperature & Wind (next 1 h):** Measured temperature, feels-like temperature, wind speed, gusts, wind direction, and a live vector weather icon.
  - **Weather Warnings (next 1 h):** Official FMI CAP v1.2 warnings active now or starting within the next hour, filtered locally by area names and coordinate polygon containment.
- **Today — Next 12 Hours:** Full-width hourly precipitation bar chart (mm/h), precipitation probability (%), temperature, wind speed, and a timeline warning bar marking any FMI warning starting within the next 12 hours.
- **Battery & Charging Indicator:** Compact top-bar battery icon, percentage, and clear charging indicator.
- **Scheduled Updates, Night Quiet Hours & Instant Button Refresh:**
  - Automatically refreshes every **15 minutes** during daytime (`06:00–22:00`) using parallel FMI API requests.
  - Turns Wi-Fi off during night quiet hours (`22:00–06:00`) to conserve power and reconnects automatically at `06:00`.
  - Pressing the middle physical button (`KEY_HOME`) triggers an immediate manual refresh at any time.
- **Extensible Architecture:** Modular layout and a generic `internal/provider` interface make it straightforward to plug in additional API data sources later.

### How Slipperiness Risk (`LIUKKAUS / KELI`) Is Calculated

Unlike precipitation or temperature, slipperiness is inferred from multiple FMI signals over the **next 60 minutes** (`internal/weather/dogwalk.go`), evaluated in priority order:

1. **Alert — `ERITTÄIN LIUKASTA` (inverted black tile):** Triggered when either an official FMI warning mentioning pedestrian/traffic weather or slipperiness (`jalankulku`, `liukas`, `jäätäv`, `liikennesää`) is active or starting within **1 hour**, **or** freezing drizzle/rain (WMO codes `56`, `57`, `66`, `67`) is present in the next hour.
2. **Caution — `Mahdollisesti liukasta` (accented tile):** Triggered when the next-hour temperature is in the near-freezing band (**`-3.0 °C` to `+1.5 °C`**) **and** at least one surface moisture factor is present:
   - Rain or wet precipitation (`>= 0.05 mm/h`), **or**
   - Snow cover measured at the FMI station (`snow_aws >= 1 cm`), **or**
   - High relative humidity (`rh >= 85%`, indicating damp/refreezing surfaces).
3. **OK — `Pakkaskeli` (light tile):** Next-hour minimum temperature is below **`-3.0 °C`** (dry freezing surface; still notes snow depth if `>= 1 cm`).
4. **OK — `Ei liukkautta` (light tile):** All other above-freezing conditions without freezing warnings.

---

## Technical Specifications

| Component | Details |
|---|---|
| **Language & Binary** | Go (`CGO_ENABLED=0`), single statically linked zero-dependency binary (~7.5 MB) |
| **Target Architecture** | 32-bit ARM Linux (`GOOS=linux GOARCH=arm GOARM=7`, ARMv7 EABI5) |
| **Display & Rendering** | 10.3" 16-level grayscale e-Ink (`1404×1872` portrait / `1872×1404` landscape), direct `/dev/fb0` (16-bit RGB565, 1408 px stride), cold-boot EPDC initialization (`FBIOPUT_VSCREENINFO`) + `MXCFB_SEND_UPDATE` ioctl (full GC16 refresh) |
| **Screen Rotation** | Software rotation `0°`, `90°`, `180°`, or `270°` configurable via `config.json` |
| **Fonts & Graphics** | Embedded TrueType fonts (`golang.org/x/image/font/gofont`); all weather, wind, battery, and warning icons are drawn as crisp vectors with no external image assets |
| **Weather Data (FMI)** | Finnish Meteorological Institute open data (`opendata.fmi.fi/wfs` & `alerts.fmi.fi/cap/feed/atom_fi-FI.xml`): 10-min station observations, meteorologist-edited 15-min & hourly forecasts, HARMONIE wind gusts, and CAP v1.2 warnings — fetched in parallel |
| **Power & Input** | Night Wi-Fi power management (`wpa_supplicant@wlan0`, `systemd-networkd`, `wlan0`), physical button listener (`/dev/input/event1`, `KEY_HOME`), Linux sysfs battery telemetry (`/sys/class/power_supply/*/capacity` & `status`) |
| **Background Service** | `systemd` unit (`deploy/weather-display.service`) for automatic startup on boot |

---

## Changing Location & Configuration

All location and runtime settings are stored in **`config.json`**. To adapt the display to another location in Finland, edit these fields:

```json
{
  "location_name": "Etu-Töölö, Helsinki",
  "latitude": 60.1745,
  "longitude": 24.9250,
  "timezone": "Europe/Helsinki",
  "fmi_station_id": "100971",
  "fmi_station_name": "Kaisaniemi",
  "warning_areas": [
    "Helsinki",
    "Uusimaa"
  ],
  "update_interval_minutes": 15,
  "rotation": 270,
  "quiet_start_hour": 22,
  "quiet_end_hour": 6,
  "power_save": true
}
```

### Configuration Fields
- **`location_name`**: Display name shown in the top-left header.
- **`latitude` / `longitude`**: Coordinates used for FMI point forecasts, sunrise/sunset calculations, and CAP warning polygon matching.
- **`fmi_station_id` & `fmi_station_name`**: Nearest FMI observation station FMISID and label (e.g., Helsinki Kaisaniemi `100971`, Tampere Härmälä `101124`, Turku Artukainen `100949`, Oulu Kaukovainio `101799`). See the official FMI station list at [en.ilmatieteenlaitos.fi/observation-stations](https://en.ilmatieteenlaitos.fi/observation-stations).
- **`warning_areas`**: List of Finnish municipality, region, or sea area names to match in FMI CAP warnings.
- **`rotation`**: Screen orientation in degrees — `0` (portrait), `90` (landscape, buttons on left), `180` (portrait upside-down), `270` (landscape, buttons on right).
- **`update_interval_minutes`**: Daytime automatic refresh interval in minutes (default `15`).
- **`quiet_start_hour` / `quiet_end_hour`**: Night quiet hours during which Wi-Fi is turned off (`22` to `6` by default).

---

## Building & Local Preview

```bash
# Render a live preview PNG locally (works on macOS / Linux)
go run . -preview preview.png

# Cross-compile static ARMv7 Linux binary
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -ldflags="-s -w" -o build/eink-weather-display .

# Deploy to device over SSH
./deploy/deploy.sh <DEVICE_IP>
```

---

## License

- **Source code:** [MIT License](LICENSE) — free to use, modify, and distribute.
- **Weather data:** Finnish Meteorological Institute Open Data ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)).
- **Fonts:** Go Fonts (`golang.org/x/image/font/gofont`, BSD-3-Clause).
