package firewall

import (
	"context"
	"os"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

// Based on the GeoIP settings test in browningluke/opnsense-go#93 by @brennanneoh.
func TestAliasGeoIP(t *testing.T) {
	c := &Controller{Api: api.NewClient(api.Options{
		Uri:           os.Getenv("OPNSENSE_URI"),
		APIKey:        os.Getenv("OPNSENSE_API_KEY"),
		APISecret:     os.Getenv("OPNSENSE_API_SECRET"),
		AllowInsecure: true,
		MaxBackoff:    30,
		MinBackoff:    1,
		MaxRetries:    4,
	})}
	ctx := context.Background()

	before, err := c.AliasGeoIPGet(ctx)
	if err != nil {
		t.Fatalf("AliasGeoIPGet: %v", err)
	}
	t.Cleanup(func() {
		if res, err := c.AliasGeoIPSet(ctx, &before.Alias); err != nil || res.Result != "saved" {
			t.Errorf("AliasGeoIPSet (restore) = %+v, %v", res, err)
		}
	})

	want := AliasGeoIPBody{GeoIP: AliasGeoIP{URL: "https://geoip.example.com/GeoLite2-Country-CSV.zip"}}
	if res, err := c.AliasGeoIPSet(ctx, &want); err != nil || res.Result != "saved" {
		t.Fatalf("AliasGeoIPSet = %+v, %v", res, err)
	}
	got, err := c.AliasGeoIPGet(ctx)
	if err != nil || got.Alias != want {
		t.Fatalf("AliasGeoIPGet after set = %+v, %v", got, err)
	}
}
