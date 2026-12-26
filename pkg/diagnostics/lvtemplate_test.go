package diagnostics

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
	"github.com/browningluke/opnsense-go/pkg/errs"
)

func TestLiveViewTemplate(t *testing.T) {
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

	tmpl := &LiveViewTemplate{
		Name:    "tfacc-lvtemplate",
		Or:      "1",
		Filters: api.SelectedMapList{"action=block", "src or dst~192.0.2.1"},
	}
	id, err := c.AddLiveViewTemplate(ctx, tmpl)
	if err != nil {
		t.Fatalf("AddLiveViewTemplate: %v", err)
	}
	t.Cleanup(func() { _ = c.DeleteLiveViewTemplate(ctx, id) })

	got, err := c.GetLiveViewTemplate(ctx, id)
	if err != nil {
		t.Fatalf("GetLiveViewTemplate: %v", err)
	}
	// GET returns the filters as a map; SelectedMapList sorts its keys.
	if got.Name != tmpl.Name || got.Or != "1" || !slices.Equal(got.Filters, api.SelectedMapList{"action=block", "src or dst~192.0.2.1"}) {
		t.Fatalf("template = %+v", got)
	}

	tmpl.Name = "tfacc-lvtemplate-2"
	tmpl.Or = "0"
	tmpl.Filters = api.SelectedMapList{"dstport=443"}
	if err := c.UpdateLiveViewTemplate(ctx, id, tmpl); err != nil {
		t.Fatalf("UpdateLiveViewTemplate: %v", err)
	}
	if got, err = c.GetLiveViewTemplate(ctx, id); err != nil || got.Name != tmpl.Name || got.Or != "0" || !slices.Equal(got.Filters, tmpl.Filters) {
		t.Fatalf("template after update = %+v, %v", got, err)
	}

	if err := c.DeleteLiveViewTemplate(ctx, id); err != nil {
		t.Fatalf("DeleteLiveViewTemplate: %v", err)
	}
	_, err = c.GetLiveViewTemplate(ctx, id)
	var nf *errs.NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("GetLiveViewTemplate after delete: err = %v, want NotFoundError", err)
	}
}
