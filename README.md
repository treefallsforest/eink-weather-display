# e-Ink Weather Display (Suomenkielinen säänäyttö)

> **English:** A standalone Go weather dashboard for ARMv7 Linux e-Ink displays, fetching real-time observations, forecasts, and warnings from the Finnish Meteorological Institute (FMI). It refreshes automatically every 15 minutes during the day (06:00–22:00), turns Wi-Fi off during night quiet hours (22:00–06:00) to save battery, and supports instant manual refresh via the middle physical button. The UI is in **Finnish** — to translate it into another language, edit the labels in `internal/render/landscape.go`, `internal/render/dashboard.go`, `internal/weather/dogwalk.go`, and `internal/weather/wmo.go` (FMI warnings also provide `atom_en-GB.xml` / `atom_sv-FI.xml`, and `internal/weather/openmeteo.go` is included for global locations outside Finland).

![e-Ink Weather Display](docs/screenshot.png?v=3)

---

Itsenäinen, **suomenkielinen** e-Ink-säänäyttösovellus Linux-pohjaiselle e-Ink-laitteelle. Sovellus hakee säätiedot suoraan **Ilmatieteen laitoksen (FMI)** avoimesta datasta ilman erillistä palvelinta tai API-avaimia ja piirtää selkeän, kaukaa luettavan näkymän suoraan e-Ink-näytön framebufferiin.

> **Kieli:** Käyttöliittymä, sääkuvaukset, koiralenkkisään arviot ja varoitukset ovat **suomenkielisiä**.

---

## Ominaisuudet

- **Koiralenkkisää (seuraava tunti):** Koko yläosan levyinen, kaukaa luettava nelikenttä, jossa fontit skaalautuvat ja rivittyvät automaattisesti tilan mukaan:
  - **Sade (1 h):** Poutaa / heikkoa sadetta / sataa (mm/h) sekä alkamisaika.
  - **Liukkaus / keli:** Huomioi FMI:n jalankulku- ja liikennesäävaroitukset, jäätävän sateen, nollakelin kosteuden/sateen sekä lumisyvyyden.
  - **Lämpö & tuuli (1 h):** Mitattu lämpötila, *tuntuu kuin*, tuulen nopeus, puuskat, tuulensuunta ja sääkuvake.
  - **Säävaroitukset (FMI):** Viralliset suomenkieliset CAP-säävaroitukset halutuille alueille sekä koordinaattipolygonien tarkistus.
- **Tänään — seuraavat 12 tuntia:** Täysleveä tuntikohtainen sadepalkisto (mm/h), sateen todennäköisyys (%), lämpötila ja tuuli.
- **Akku- ja lataustila:** Yläpalkissa akkukuvake, prosenttimäärä sekä selkeä latausilmaisin.
- **Automaattinen päivitys, yötauko & nappipäivitys:** Päivisin (klo 06–22) näyttö päivittyy automaattisesti **15 minuutin välein** rinnakkaisilla FMI-hauilla — ja fyysisen keskinapin painallus päivittää sään heti milloin tahansa. Yöllä (klo 22–06) Wi-Fi sammutetaan virran säästämiseksi ja nostetaan automaattisesti takaisin ylös aamulla klo 06.
- **Laajennettava arkkitehtuuri:** Modulaarinen rakenne (`internal/provider`) mahdollistaa uusien API-tietolähteiden lisäämisen myöhemmin.

---

## Tekniset speksit

| Ominaisuus | Tekniset tiedot |
|---|---|
| **Kieli & binääri** | Go (`CGO_ENABLED=0`), yksi staattisesti linkitetty nollariippuvuusbinääri (~7,5 Mt) |
| **Kohdearkkitehtuuri** | 32-bit ARM Linux (`GOOS=linux GOARCH=arm GOARM=7`, ARMv7 EABI5) |
| **Näyttö & piirto** | 10,3" 16-sävyinen harmaasävy-e-Ink (`1404×1872` pysty / `1872×1404` vaaka), suora `/dev/fb0` (16-bit RGB565, 1408 px stride), EPDC-alustus (`FBIOPUT_VSCREENINFO`) + `MXCFB_SEND_UPDATE` ioctl (GC16-täyspäivitys) |
| **Näytön kääntö** | Ohjelmistopohjainen kääntö `0°`, `90°`, `180°` tai `270°` (`config.json`) |
| **Fontit & grafiikka** | Upotetut TrueType-fontit (`golang.org/x/image/font/gofont`), kaikki sää-, tuuli-, akku- ja varoituskuvakkeet piirretään vektoreina ilman ulkoisia kuvatiedostoja |
| **Säädata (100 % FMI)** | Ilmatieteen laitoksen avoin data (`opendata.fmi.fi/wfs` & `alerts.fmi.fi/cap/feed/atom_fi-FI.xml`): lähimmän sääaseman 10 min havainnot, meteorologien editoitu 15 min ja tuntiennuste, HARMONIE-puuskaennusteet sekä CAP v1.2 -varoitukset — haetaan rinnakkain |
| **Virranhallinta** | Wi-Fi:n automaattinen sammutus akkukäytöllä (`wpa_supplicant@wlan0`, `systemd-networkd`, `wlan0`), fyysisen keskinapin kuuntelu (`/dev/input/event1`, `KEY_HOME`), akun tila (`/sys/class/power_supply/*/capacity` & `status`) |
| **Taustapalvelu** | `systemd`-yksikkö (`deploy/weather-display.service`), automaattinen käynnistys uudelleenkäynnistyksen jälkeen |

---

## Sijainnin ja asetusten vaihtaminen

Kaikki sijainti- ja käyttöasetukset löytyvät tiedostosta **`config.json`**. Jos haluat käyttää näyttöä toisella paikkakunnalla Suomessa, muokkaa nämä kentät:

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
    "Uusimaa",
    "Suomenlahti"
  ],
  "update_interval_minutes": 15,
  "active_interval_minutes": 10,
  "rotation": 270,
  "quiet_start_hour": 22,
  "quiet_end_hour": 6,
  "power_save": true,
  "button_sleep": true
}
```

### Kenttien selitykset
- **`location_name`**: Otsikossa näkyvä paikkakunnan tai kaupunginosan nimi.
- **`latitude` / `longitude`**: Oman sijainnin koordinaatit (käytetään FMI:n piste-ennusteisiin, auringon nousu-/laskuaikoihin ja CAP-varoitusten aluepolygoneihin).
- **`fmi_station_id` & `fmi_station_name`**: Lähimmän Ilmatieteen laitoksen havaintoaseman FMISID-tunnus ja nimi (esim. Helsinki Kaisaniemi `100971`, Tampere Härmälä `101124`, Turku Artukainen `100949`, Oulu Kaukovainio `101799`). Asemalistaus löytyy osoitteesta [ilmatieteenlaitos.fi/havaintoasemat](https://www.ilmatieteenlaitos.fi/havaintoasemat).
- **`warning_areas`**: Lista alueista (kunta, maakunta, merialue), joiden FMI-säävaroitukset näytetään.
- **`rotation`**: Näytön suunta asteina — `0` (pysty), `90` (vaaka, napit vasemmalla), `180` (pysty ylösalaisin), `270` (vaaka, napit oikealla).
- **`button_sleep`**: `true` = akkukäytöllä Wi-Fi pysyy pois päältä ja päivitys tapahtuu fyysisen keskinapin painalluksesta; `false` = automaattinen ajastettu päivitys.

---

## Kääntäminen ja esikatselu

```bash
# Esikatselukuva PNG-tiedostoksi (toimii suoraan macOS:lla / Linuxilla)
go run . -preview preview.png

# Kääntäminen kohdelaitteelle (ARMv7 Linux, staattinen binääri)
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -ldflags="-s -w" -o build/eink-weather-display .

# Siirto laitteelle SSH:n yli
./deploy/deploy.sh <LAITTEEN_IP>
```

---

## Lisenssi / License

- **Lähdekoodi:** [MIT-lisenssi](LICENSE) — vapaasti käytettävissä, muokattavissa ja jaettavissa.
- **Säädata:** Ilmatieteen laitoksen avoin data ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)).
- **Fontit:** Go-fontit (`golang.org/x/image/font/gofont`, BSD-3-Clause).
