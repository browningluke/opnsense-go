package ids

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/browningluke/opnsense-go/pkg/api"
	"github.com/browningluke/opnsense-go/pkg/errs"
)

// Rulesets (Services > Intrusion Detection > Administration > Download) are
// keyed by file name and always exist, because their metadata ships with
// OPNsense. There is no add or delete: SetRuleset enables or disables one.

type Ruleset struct {
	Filename         string `json:"filename"`
	Description      string `json:"description"`
	DocumentationURL string `json:"documentation_url"`
	Enabled          string `json:"enabled"`
}

// GetRuleset returns the ruleset with this file name, or errs.ErrNotFound when
// OPNsense has no such ruleset (get_ruleset answers []).
func (c *Controller) GetRuleset(ctx context.Context, filename string) (*Ruleset, error) {
	opts := api.RPCOpts{BaseEndpoint: "/ids/settings/getRuleset", Method: "GET", PathParameters: []string{filename}}
	var typeErr *json.UnmarshalTypeError
	rs, err := api.Call(c.Client(), ctx, opts, &Ruleset{})
	if errors.As(err, &typeErr) {
		return nil, errs.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get ruleset %q: %w", filename, err)
	}
	return rs, nil
}

// SetRuleset enables or disables the ruleset and reconfigures IDS, as the web
// UI's Apply does. Enabling does not download the rules; the rule update job
// (or Download & Update Rules) does that.
func (c *Controller) SetRuleset(ctx context.Context, filename string, enabled bool) error {
	value := "0"
	if enabled {
		value = "1"
	}
	opts := api.RPCOpts{
		BaseEndpoint:   "/ids/settings/setRuleset",
		Method:         "POST",
		PathParameters: []string{filename},
		BodyParameters: map[string]interface{}{"enabled": value},
	}
	res, err := api.Call(c.Client(), ctx, opts, &api.ActionResult{})
	if err != nil {
		return fmt.Errorf("set ruleset %q: %w", filename, err)
	}
	if res.Result != "saved" {
		// OPNsense answers "failed" without detail for a file name it doesn't know.
		return fmt.Errorf("set ruleset %q: OPNsense answered %q (unknown file name?)", filename, res.Result)
	}
	return c.Client().ReconfigureService(ctx, idsReconfigureEndpoint)
}

// PolicyRulesetNames maps the ruleset UUIDs that Policy.Rulesets holds to
// their file names. OPNsense only offers enabled rulesets.
func (c *Controller) PolicyRulesetNames(ctx context.Context) (map[string]string, error) {
	res := &struct {
		Policy struct {
			Rulesets json.RawMessage `json:"rulesets"`
		} `json:"policy"`
	}{}
	opts := api.RPCOpts{BaseEndpoint: "/ids/settings/getPolicy", Method: "GET"}
	if _, err := api.Call(c.Client(), ctx, opts, res); err != nil {
		return nil, fmt.Errorf("list policy rulesets: %w", err)
	}
	options := map[string]struct {
		Value string `json:"value"`
	}{}
	var typeErr *json.UnmarshalTypeError
	// OPNsense sends [] instead of {} when no ruleset is enabled.
	if err := json.Unmarshal(res.Policy.Rulesets, &options); err != nil && !errors.As(err, &typeErr) {
		return nil, fmt.Errorf("list policy rulesets: %w", err)
	}
	names := make(map[string]string, len(options))
	for uuid, o := range options {
		names[uuid] = o.Value
	}
	return names, nil
}
