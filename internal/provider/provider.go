package provider

import "context"

// DataProvider is a generic interface for external API data sources.
// Additional API widgets (e.g. HSL transit, electricity spot price, calendar)
// can implement this interface and register into the dashboard pipeline.
type DataProvider interface {
	Name() string
	Refresh(ctx context.Context) error
}
