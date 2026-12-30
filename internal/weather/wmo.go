package weather

type IconKind string

const (
	IconClear        IconKind = "clear"
	IconPartlyCloudy IconKind = "partly_cloudy"
	IconCloudy       IconKind = "cloudy"
	IconFog          IconKind = "fog"
	IconDrizzle      IconKind = "drizzle"
	IconRain         IconKind = "rain"
	IconHeavyRain    IconKind = "heavy_rain"
	IconSnow         IconKind = "snow"
	IconThunder      IconKind = "thunder"
)

func DescriptionFI(code int) string {
	switch code {
	case 0:
		return "Selkeää"
	case 1:
		return "Melko selkeää"
	case 2:
		return "Puolipilvistä"
	case 3:
		return "Pilvistä"
	case 45, 48:
		return "Sumua"
	case 51:
		return "Heikkoa tihkusadetta"
	case 53:
		return "Tihkusadetta"
	case 55:
		return "Tiheää tihkusadetta"
	case 56, 57:
		return "Jäätävää tihkua"
	case 61:
		return "Heikkoa sadetta"
	case 63:
		return "Sadetta"
	case 65:
		return "Voimakasta sadetta"
	case 66, 67:
		return "Jäätävää sadetta"
	case 71:
		return "Heikkoa lumisadetta"
	case 73:
		return "Lumisadetta"
	case 75:
		return "Voimakasta lumisadetta"
	case 77:
		return "Lumijyväsiä"
	case 80:
		return "Heikkoja sadekuuroja"
	case 81:
		return "Sadekuuroja"
	case 82:
		return "Voimakkaita sadekuuroja"
	case 85, 86:
		return "Lumikuuroja"
	case 95:
		return "Ukkosta"
	case 96, 99:
		return "Ukkosta ja rakeita"
	default:
		return "Vaihtelevaa"
	}
}

func IconForWMO(code int) IconKind {
	switch code {
	case 0, 1:
		return IconClear
	case 2:
		return IconPartlyCloudy
	case 3:
		return IconCloudy
	case 45, 48:
		return IconFog
	case 51, 53, 55, 56, 57:
		return IconDrizzle
	case 61, 63, 66, 80, 81:
		return IconRain
	case 65, 67, 82:
		return IconHeavyRain
	case 71, 73, 75, 77, 85, 86:
		return IconSnow
	case 95, 96, 99:
		return IconThunder
	default:
		return IconCloudy
	}
}

func WindDirectionFI(deg float64) string {
	dirs := []string{"N (Pohj.)", "NE (Koil.)", "E (Itä)", "SE (Kaak.)", "S (Etelä)", "SW (Loun.)", "W (Länsi)", "NW (Luode)"}
	idx := int((deg+22.5)/45.0) % 8
	if idx < 0 {
		idx += 8
	}
	return dirs[idx]
}

func WindDirectionShort(deg float64) string {
	dirs := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	idx := int((deg+22.5)/45.0) % 8
	if idx < 0 {
		idx += 8
	}
	return dirs[idx]
}
