package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

const (
	marineAPIURL   = "https://marine-api.open-meteo.com/v1/marine"
	geocodeURL     = "https://geocoding-api.open-meteo.com/v1/search"
	ipAPIURL       = "http://ip-api.com/json/"
	overpassAPIURL = "https://overpass-api.de/api/interpreter"
	version        = "1.0.0"
)

var (
	latitude  float64
	longitude float64
)

type MarineData struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Hourly    struct {
		Time               []string  `json:"time"`
		WaveHeight         []float64 `json:"wave_height"`
		WaveDirection      []float64 `json:"wave_direction"`
		WavePeriod         []float64 `json:"wave_period"`
		WindWaveHeight     []float64 `json:"wind_wave_height"`
		SwellWaveHeight    []float64 `json:"swell_wave_height"`
		SwellWavePeriod    []float64 `json:"swell_wave_period"`
		SwellWaveDirection []float64 `json:"swell_wave_direction"`
	} `json:"hourly"`
}

type GeocodingResponse struct {
	Results []GeoResult `json:"results"`
}

type GeoResult struct {
	Name        string  `json:"name"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Country     string  `json:"country"`
	Admin1      string  `json:"admin1"`
	FeatureCode string  `json:"feature_code"`
}

type IPLocation struct {
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	City    string  `json:"city"`
	Country string  `json:"country"`
	Status  string  `json:"status"`
}

type Beach struct {
	Name     string
	Distance float64
	Lat      float64
	Lon      float64
	Location string
}

type OverpassResponse struct {
	Elements []OverpassElement `json:"elements"`
}

type OverpassElement struct {
	Type   string            `json:"type"`
	ID     int64             `json:"id"`
	Lat    float64           `json:"lat"`
	Lon    float64           `json:"lon"`
	Tags   map[string]string `json:"tags"`
	Center *OverpassCenter   `json:"center,omitempty"`
}

type OverpassCenter struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

var (
	cyan   = color.New(color.FgCyan, color.Bold)
	green  = color.New(color.FgGreen, color.Bold)
	yellow = color.New(color.FgYellow, color.Bold)
	red    = color.New(color.FgRed, color.Bold)
	blue   = color.New(color.FgBlue, color.Bold)
	white  = color.New(color.FgWhite, color.Bold)
)

func main() {
	var rootCmd = &cobra.Command{
		Use:   "surfcast",
		Short: "🏄 Surf forecast CLI - Get wave conditions anywhere",
		Long: cyan.Sprint(`
╔═══════════════════════════════════════════╗
║   🏄  Surfcast - Surf Forecast CLI  🏄   ║
╚═══════════════════════════════════════════╝

Get detailed surf forecasts for any location worldwide.
Displays wave height, swell, period, and direction.
`),
		Version: version,
	}

	var forecastCmd = &cobra.Command{
		Use:   "forecast [location]",
		Short: "Get surf forecast for a location",
		Long: `Get detailed surf forecast including wave height, swell, period, and direction.

Examples:
  surfcast forecast                    # Use current location (shows beaches)
  surfcast forecast "Lisbon, Portugal" # Search by name
  surfcast forecast "Malibu"           # Search by name
  surfcast forecast --lat 33.8 --lon -118.4  # Use coordinates`,
		Run: runForecast,
	}

	forecastCmd.Flags().Float64VarP(&latitude, "lat", "", 0, "Latitude coordinate")
	forecastCmd.Flags().Float64VarP(&longitude, "lon", "", 0, "Longitude coordinate")

	rootCmd.AddCommand(forecastCmd)

	if err := rootCmd.Execute(); err != nil {
		red.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runForecast(cmd *cobra.Command, args []string) {
	var lat, lon float64
	var locationName string
	var err error

	// Determine location source
	if latitude != 0 && longitude != 0 {
		lat = latitude
		lon = longitude
		locationName = fmt.Sprintf("%.4f°, %.4f°", lat, lon)
	} else if len(args) > 0 {
		location := strings.Join(args, " ")
		cyan.Printf("\n🔍 Searching for: %s\n", location)
		lat, lon, locationName, err = geocodeLocation(location)
		if err != nil {
			red.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	} else {
		cyan.Println("\n📍 Using current location...")
		lat, lon, locationName, err = getCurrentLocation()
		if err != nil {
			red.Fprintf(os.Stderr, "Error getting current location: %v\n", err)
			yellow.Println("\n💡 Tip: Use 'surfcast forecast <location>' or --lat/--lon flags")
			os.Exit(1)
		}
	}

	green.Printf("✓ Found: %s\n\n", locationName)

	// Always show nearby beaches
	beaches := getNearbyBeaches(lat, lon, locationName)

	if len(beaches) > 0 {
		displayBeachSelection(beaches, lat, lon, locationName)
	} else {
		// If no beaches found, just show forecast for the location
		fetchAndDisplayForecast(lat, lon, locationName)
	}
}

func displayBeachSelection(beaches []Beach, centerLat, centerLon float64, centerName string) {
	blue.Println("╔═══════════════════════════════════════════════════════════════════╗")
	blue.Println("║                🏖️  BEACHES IN 30KM RADIUS                        ║")
	blue.Println("╚═══════════════════════════════════════════════════════════════════╝")

	maxDisplay := 15
	if len(beaches) < maxDisplay {
		maxDisplay = len(beaches)
	}

	for i := 0; i < maxDisplay; i++ {
		beach := beaches[i]
		fetchAndDisplayForecast(beach.Lat, beach.Lon, beach.Location)
		if i < maxDisplay-1 {
			fmt.Println()
		}
	}
}

func fetchAndDisplayForecast(lat, lon float64, locationName string) {
	spinner := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	done := make(chan bool)
	go func() {
		i := 0
		for {
			select {
			case <-done:
				return
			default:
				fmt.Printf("\r%s Fetching surf forecast... ", cyan.Sprint(spinner[i%len(spinner)]))
				time.Sleep(100 * time.Millisecond)
				i++
			}
		}
	}()

	data, err := fetchForecast(lat, lon)
	done <- true
	fmt.Print("\r                                    \r")

	if err != nil {
		red.Fprintf(os.Stderr, "Error fetching forecast: %v\n", err)
		os.Exit(1)
	}

	if data == nil {
		red.Println("⚠️  No data returned from API")
		os.Exit(1)
	}

	if len(data.Hourly.Time) == 0 {
		red.Println("⚠️  No forecast times available")
		yellow.Printf("Debug: Got %d time entries\n", len(data.Hourly.Time))
		os.Exit(1)
	}

	displayForecast(data, locationName)
}

func getCurrentLocation() (float64, float64, string, error) {
	resp, err := http.Get(ipAPIURL)
	if err != nil {
		return 0, 0, "", fmt.Errorf("failed to get location: %w", err)
	}
	defer resp.Body.Close()

	var loc IPLocation
	if err := json.NewDecoder(resp.Body).Decode(&loc); err != nil {
		return 0, 0, "", fmt.Errorf("failed to parse location: %w", err)
	}

	if loc.Status == "fail" {
		return 0, 0, "", fmt.Errorf("failed to determine location")
	}

	locationName := loc.City + ", " + loc.Country
	return loc.Lat, loc.Lon, locationName, nil
}

func geocodeLocation(query string) (float64, float64, string, error) {
	url := fmt.Sprintf("%s?name=%s&count=1&language=en&format=json",
		geocodeURL, strings.ReplaceAll(query, " ", "+"))

	resp, err := http.Get(url)
	if err != nil {
		return 0, 0, "", fmt.Errorf("failed to search location: %w", err)
	}
	defer resp.Body.Close()

	var geoResp GeocodingResponse
	if err := json.NewDecoder(resp.Body).Decode(&geoResp); err != nil {
		return 0, 0, "", fmt.Errorf("failed to parse geocoding response: %w", err)
	}

	if len(geoResp.Results) == 0 {
		return 0, 0, "", fmt.Errorf("location not found")
	}

	result := geoResp.Results[0]
	locationName := result.Name
	if result.Admin1 != "" {
		locationName += ", " + result.Admin1
	}
	if result.Country != "" {
		locationName += ", " + result.Country
	}

	return result.Latitude, result.Longitude, locationName, nil
}

func getNearbyBeaches(lat, lon float64, locationName string) []Beach {
	// Try Overpass API first (Primary Source)
	beaches, err := fetchBeachesFromOverpass(lat, lon)
	if err == nil && len(beaches) > 0 {
		// Sort by distance
		sort.Slice(beaches, func(i, j int) bool {
			return beaches[i].Distance < beaches[j].Distance
		})
		return beaches
	}

	// Fallback: Simple search if Overpass fails
	// Just search for "beach" near the location
	beachMap := make(map[string]Beach)

	// Extract country/region for context
	parts := strings.Split(locationName, ",")
	var searchSuffix string
	if len(parts) >= 1 {
		searchSuffix = strings.TrimSpace(parts[0])
	}

	query := "beach"
	if searchSuffix != "" {
		query = fmt.Sprintf("beach %s", searchSuffix)
	}

	url := fmt.Sprintf("%s?name=%s&count=10&language=en&format=json",
		geocodeURL, strings.ReplaceAll(query, " ", "+"))

	resp, err := http.Get(url)
	if err == nil {
		var geoResp GeocodingResponse
		json.NewDecoder(resp.Body).Decode(&geoResp)
		resp.Body.Close()

		for _, result := range geoResp.Results {
			dist := haversineDistance(lat, lon, result.Latitude, result.Longitude)

			// Only include places within 50km
			if dist <= 50 {
				key := fmt.Sprintf("%.4f,%.4f", result.Latitude, result.Longitude)
				if _, exists := beachMap[key]; !exists {
					location := result.Name
					if result.Admin1 != "" && result.Admin1 != result.Name {
						location += ", " + result.Admin1
					}
					beachMap[key] = Beach{
						Name:     result.Name,
						Distance: dist,
						Lat:      result.Latitude,
						Lon:      result.Longitude,
						Location: location,
					}
				}
			}
		}
	}

	// Convert map to slice and sort by distance
	beaches = make([]Beach, 0, len(beachMap))
	for _, beach := range beachMap {
		beaches = append(beaches, beach)
	}
	sort.Slice(beaches, func(i, j int) bool {
		return beaches[i].Distance < beaches[j].Distance
	})

	return beaches
}

func fetchBeachesFromOverpass(lat, lon float64) ([]Beach, error) {
	// Query for nodes and ways tagged as natural=beach within 30km
	// We use [out:json] and [timeout:10] to ensure JSON response and reasonable timeout
	query := fmt.Sprintf(`[out:json][timeout:10];
(
  node["natural"="beach"](around:30000,%.4f,%.4f);
  way["natural"="beach"](around:30000,%.4f,%.4f);
  node["leisure"="beach_resort"](around:30000,%.4f,%.4f);
  way["leisure"="beach_resort"](around:30000,%.4f,%.4f);
  node["tourism"="beach"](around:30000,%.4f,%.4f);
);
out center;`, lat, lon, lat, lon, lat, lon, lat, lon, lat, lon)

	resp, err := http.PostForm(overpassAPIURL, url.Values{"data": {query}})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("overpass API returned status: %d", resp.StatusCode)
	}

	var opResp OverpassResponse
	if err := json.NewDecoder(resp.Body).Decode(&opResp); err != nil {
		return nil, err
	}

	var beaches []Beach
	seenNames := make(map[string]bool)

	for _, el := range opResp.Elements {
		name := el.Tags["name"]
		if name == "" {
			continue // Skip unnamed beaches
		}

		if seenNames[name] {
			continue // Simple deduplication by name
		}
		seenNames[name] = true

		// Determine coordinates
		elLat := el.Lat
		elLon := el.Lon
		if el.Type == "way" && el.Center != nil {
			elLat = el.Center.Lat
			elLon = el.Center.Lon
		}

		dist := haversineDistance(lat, lon, elLat, elLon)

		beaches = append(beaches, Beach{
			Name:     name,
			Distance: dist,
			Lat:      elLat,
			Lon:      elLon,
			Location: name, // Overpass doesn't give full address easily, use name
		})
	}

	return beaches, nil
}

func haversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371 // Earth's radius in kilometers

	lat1Rad := lat1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	deltaLat := (lat2 - lat1) * math.Pi / 180
	deltaLon := (lon2 - lon1) * math.Pi / 180

	a := math.Sin(deltaLat/2)*math.Sin(deltaLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(deltaLon/2)*math.Sin(deltaLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return R * c
}

func fetchForecast(lat, lon float64) (*MarineData, error) {
	url := fmt.Sprintf("%s?latitude=%.4f&longitude=%.4f&hourly=wave_height,wave_direction,wave_period,wind_wave_height,swell_wave_height,swell_wave_period,swell_wave_direction&forecast_days=3",
		marineAPIURL, lat, lon)

	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API returned status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var data MarineData
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w\nResponse: %s", err, string(body))
	}

	return &data, nil
}

func displayForecast(data *MarineData, locationName string) {
	if data == nil || len(data.Hourly.Time) == 0 {
		return
	}

	cyan.Println("┌───────────────────────────────────────────────────────────────────┐")
	cyan.Printf("│ 🏄 %-63s │\n", truncateString(locationName, 63))
	cyan.Println("└───────────────────────────────────────────────────────────────────┘")

	now := time.Now().Add(-1 * time.Hour)
	displayedHours := 0
	maxHours := 24 // Only show 24 hours (1 day)

	for i := 0; i < len(data.Hourly.Time) && displayedHours < maxHours; i++ {
		t, err := time.Parse(time.RFC3339, data.Hourly.Time[i])
		if err != nil {
			t, err = time.Parse("2006-01-02T15:04", data.Hourly.Time[i])
			if err != nil {
				continue
			}
		}

		if t.Before(now) {
			continue
		}

		// Check if we have valid data
		if i >= len(data.Hourly.WaveHeight) ||
			i >= len(data.Hourly.WavePeriod) ||
			i >= len(data.Hourly.WaveDirection) {
			continue
		}

		waveHeight := data.Hourly.WaveHeight[i]
		period := data.Hourly.WavePeriod[i]
		direction := data.Hourly.WaveDirection[i]

		rating, ratingColor := getRating(waveHeight, period)

		if displayedHours == 0 {
			white.Printf("  ⏰ %s ", t.Format("3:04PM"))
			ratingColor.Printf("%s ", rating)
			fmt.Printf("• %.1fm (%.1fft) • %.0fs • %s\n",
				waveHeight, waveHeight*3.28084, period, getDirectionName(direction))
		} else if displayedHours%3 == 0 {
			// Show every 3 hours
			white.Printf("  ⏰ %s ", t.Format("3:04PM"))
			ratingColor.Printf("%s ", rating)
			fmt.Printf("• %.1fm • %.0fs • %s\n",
				waveHeight, period, getDirectionName(direction))
		}

		displayedHours++
	}

	if displayedHours == 0 {
		yellow.Println("  ⚠️  No upcoming forecast data")
	}

	fmt.Println()
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func getRating(height, period float64) (string, *color.Color) {
	if height < 0.3 {
		return "🔵 FLAT - Not surfable", blue
	} else if height < 0.6 {
		return "⚪ TINY - Beginner friendly", white
	} else if height < 1.2 {
		return "🟢 SMALL - Good for learning", green
	} else if height < 2.0 && period > 8 {
		return "🟡 GOOD - Fun conditions", yellow
	} else if height < 2.5 && period > 10 {
		return "🟠 GREAT - Excellent surf", color.New(color.FgHiYellow, color.Bold)
	} else if height < 3.5 && period > 12 {
		return "🔴 EPIC - Advanced surfers", red
	} else if height >= 3.5 {
		return "⚠️  DANGEROUS - Experts only", color.New(color.FgRed, color.Bold, color.BgHiBlack)
	}
	return "⚪ FAIR - Average conditions", white
}

func getDirectionName(degrees float64) string {
	directions := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	index := int((degrees+22.5)/45.0) % 8
	return fmt.Sprintf("%s (%d°)", directions[index], int(degrees))
}
