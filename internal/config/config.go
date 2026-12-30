package config

import (
	"encoding/json"
	"os"
)

type Config struct {
	LocationName          string   `json:"location_name"`
	Latitude              float64  `json:"latitude"`
	Longitude             float64  `json:"longitude"`
	Timezone              string   `json:"timezone"`
	FMIStationID          string   `json:"fmi_station_id"`
	FMIStationName        string   `json:"fmi_station_name"`
	WarningAreas          []string `json:"warning_areas"`
	UpdateIntervalMinutes int      `json:"update_interval_minutes"` // calm/dry interval (e.g. 30 min)
	ActiveIntervalMinutes int      `json:"active_interval_minutes"` // rain/warning interval (e.g. 10 min)
	Rotation              int      `json:"rotation"`                // 0, 90, 180, 270
	Rotate180             bool     `json:"rotate_180,omitempty"`
	QuietStartHour        int      `json:"quiet_start_hour"` // e.g. 22 (no updates 22:00..06:00)
	QuietEndHour          int      `json:"quiet_end_hour"`   // e.g. 6
	PowerSave             bool     `json:"power_save"`       // turn off Wi-Fi on battery
	ButtonSleep           bool     `json:"button_sleep"`     // stay in mem deep sleep until physical button press
}

func Default() Config {
	return Config{
		LocationName:          "Etu-Töölö, Helsinki",
		Latitude:              60.1745,
		Longitude:             24.9250,
		Timezone:              "Europe/Helsinki",
		FMIStationID:          "100971",
		FMIStationName:        "Kaisaniemi",
		WarningAreas:          []string{"Helsinki", "Uusimaa", "Suomenlahti"},
		UpdateIntervalMinutes: 30,
		ActiveIntervalMinutes: 10,
		Rotation:              270,
		QuietStartHour:        22,
		QuietEndHour:          6,
		PowerSave:             true,
		ButtonSleep:           true,
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if cfg.UpdateIntervalMinutes <= 0 {
		cfg.UpdateIntervalMinutes = 30
	}
	if cfg.ActiveIntervalMinutes <= 0 {
		cfg.ActiveIntervalMinutes = 10
	}
	if cfg.Timezone == "" {
		cfg.Timezone = "Europe/Helsinki"
	}
	if cfg.FMIStationID == "" {
		cfg.FMIStationID = "100971"
	}
	if cfg.FMIStationName == "" {
		cfg.FMIStationName = "Kaisaniemi"
	}
	if cfg.Rotation == 0 && cfg.Rotate180 {
		cfg.Rotation = 180
	}
	return cfg, nil
}
