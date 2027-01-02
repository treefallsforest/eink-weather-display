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
	UpdateIntervalMinutes int      `json:"update_interval_minutes"`
	Rotation              int      `json:"rotation"` // 0, 90, 180, 270
	QuietStartHour        int      `json:"quiet_start_hour"`
	QuietEndHour          int      `json:"quiet_end_hour"`
	PowerSave             bool     `json:"power_save"`
}

func Default() Config {
	return Config{
		LocationName:          "Etu-Töölö, Helsinki",
		Latitude:              60.1745,
		Longitude:             24.9250,
		Timezone:              "Europe/Helsinki",
		FMIStationID:          "100971",
		FMIStationName:        "Kaisaniemi",
		WarningAreas:          []string{"Helsinki", "Uusimaa"},
		UpdateIntervalMinutes: 15,
		Rotation:              270,
		QuietStartHour:        22,
		QuietEndHour:          6,
		PowerSave:             true,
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
		cfg.UpdateIntervalMinutes = 15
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
	return cfg, nil
}
