# 🏄 Surfcast CLI

Surfcast is a powerful command-line interface for getting detailed surf forecasts for any location worldwide. It provides wave height, swell period, direction, and more, directly in your terminal.

![Surfcast Example](assets/example.png)

## Features

- 🌍 **Global Coverage**: Get forecasts for any location on Earth.
- 🏖️ **Beach Discovery**: Automatically finds nearby beaches and surf spots.
- 🌊 **Detailed Forecasts**: Wave height, period, direction, and ratings.
- 📍 **Smart Location**: Uses your current IP location or searches by name/coordinates.
- ⚡ **Fast & Free**: Powered by Open-Meteo and OpenStreetMap Overpass API.

## Installation

### From Source (Recommended)

If you have Go installed, you can install Surfcast directly:

```bash
go install github.com/pkvartsianyi/surfcast-cli@latest
```

Or clone the repository and build it yourself:

```bash
git clone https://github.com/pkvartsianyi/surfcast-cli.git
cd surfcast-cli
go build -o surfcast main.go
mv surfcast /usr/local/bin/ # Optional: Move to your PATH
```

### From Releases

Download the pre-compiled binary for your operating system from the [Releases](https://github.com/pkvartsianyi/surfcast-cli/releases) page.

## Usage

### Get Forecast for Current Location

Simply run the command without arguments to use your current IP-based location:

```bash
surfcast forecast
```

### Search for a Specific Location

You can search for any city, town, or beach by name:

```bash
surfcast forecast "Ericeira"
surfcast forecast "San Francisco"
surfcast forecast "Bondi Beach"
```

### Use Coordinates

If you know the exact coordinates:

```bash
surfcast forecast --lat 38.7223 --lon -9.1393
```

## License

MIT
