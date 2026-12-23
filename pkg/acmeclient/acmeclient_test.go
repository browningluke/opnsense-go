package acmeclient

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
	"github.com/browningluke/opnsense-go/pkg/errs"
)

func testController(t *testing.T) *Controller {
	t.Helper()
	if os.Getenv("OPNSENSE_URI") == "" {
		t.Skip("OPNSENSE_URI not set")
	}
	return &Controller{Api: api.NewClient(api.Options{
		Uri:           os.Getenv("OPNSENSE_URI"),
		APIKey:        os.Getenv("OPNSENSE_API_KEY"),
		APISecret:     os.Getenv("OPNSENSE_API_SECRET"),
		AllowInsecure: true,
		MaxBackoff:    30,
		MinBackoff:    1,
		MaxRetries:    4,
	})}
}

// TestCertificateChain builds an account, a DNS-01 validation and two restart
// actions, links them from a certificate, then reads, updates and deletes them.
// Nothing is signed, so no request reaches a CA.
func TestCertificateChain(t *testing.T) {
	c := testController(t)
	ctx := context.Background()

	cleanup := []func(){}
	defer func() {
		for i := len(cleanup) - 1; i >= 0; i-- {
			cleanup[i]()
		}
	}()
	add := func(kind string, id string, err error, del func(context.Context, string) error) string {
		t.Helper()
		if err != nil {
			if strings.Contains(err.Error(), "status code 404") {
				t.Skip("os-acme-client plugin not installed")
			}
			t.Fatalf("add %s: %v", kind, err)
		}
		cleanup = append(cleanup, func() {
			if err := del(ctx, id); err != nil {
				t.Errorf("delete %s %s: %v", kind, id, err)
			}
		})
		return id
	}

	acct := &Account{Enabled: "1", Name: "tfacc-acme-go", Email: "tfacc@example.com", CA: "letsencrypt_test", EabHmac: "hmac-secret"}
	acctID, err := c.AddAccount(ctx, acct)
	acctID = add("account", acctID, err, c.DeleteAccount)

	val := &Validation{
		Enabled: "1", Name: "tfacc-acme-go", Method: "dns01", HttpService: "opnsense", TlsalpnService: "acme",
		DnsService: "dns_cf", DnsSleep: "0", DnsCfToken: "cf-token", DnsCfAccountId: "cf-account",
	}
	valID, err := c.AddValidation(ctx, val)
	valID = add("validation", valID, err, c.DeleteValidation)

	gui := &Action{Enabled: "1", Name: "tfacc-acme-go-gui", Type: "configd_restart_gui"}
	guiID, err := c.AddAction(ctx, gui)
	guiID = add("action", guiID, err, c.DeleteAction)
	gen := &Action{Enabled: "1", Name: "tfacc-acme-go-generic", Type: "configd_generic", ConfigdGenericCommand: "cron restart"}
	genID, err := c.AddAction(ctx, gen)
	genID = add("action", genID, err, c.DeleteAction)

	cert := &Certificate{
		Enabled: "1", Name: "tfacc-acme-go.example.com", AltNames: api.SelectedMapList{"a.example.com", "b.example.com"},
		Account: api.SelectedMap(acctID), ValidationMethod: api.SelectedMap(valID), KeyLength: "key_ec256",
		RestartActions: api.SelectedMapListOrdered{genID, guiID}, AutoRenewal: "1", RenewInterval: "30", Aliasmode: "none", Ocsp: "0",
	}
	certID, err := c.AddCertificate(ctx, cert)
	certID = add("certificate", certID, err, c.DeleteCertificate)

	gotAcct, err := c.GetAccount(ctx, acctID)
	if err != nil || gotAcct.CA != "letsencrypt_test" || gotAcct.EabHmac != "hmac-secret" || gotAcct.Key != "" || gotAcct.StatusCode != "100" {
		t.Fatalf("account read back %+v, %v", gotAcct, err)
	}
	gotVal, err := c.GetValidation(ctx, valID)
	if err != nil || gotVal.DnsService != "dns_cf" || gotVal.DnsCfToken != "cf-token" || gotVal.DnsCfAccountId != "cf-account" {
		t.Fatalf("validation read back %+v, %v", gotVal, err)
	}
	gotGen, err := c.GetAction(ctx, genID)
	if err != nil || gotGen.Type != "configd_generic" || gotGen.ConfigdGenericCommand != "cron restart" {
		t.Fatalf("action read back %+v, %v", gotGen, err)
	}
	gotCert, err := c.GetCertificate(ctx, certID)
	if err != nil || gotCert.Account != api.SelectedMap(acctID) || gotCert.ValidationMethod != api.SelectedMap(valID) ||
		!reflect.DeepEqual(gotCert.AltNames, cert.AltNames) || !reflect.DeepEqual(gotCert.RestartActions, cert.RestartActions) ||
		gotCert.KeyLength != "key_ec256" || gotCert.CertRefId != "" {
		t.Fatalf("certificate read back %+v, %v", gotCert, err)
	}

	// Restart actions run in the saved order, so it must survive a round trip.
	cert.RestartActions = api.SelectedMapListOrdered{guiID, genID}
	cert.RenewInterval = "45"
	if err := c.UpdateCertificate(ctx, certID, cert); err != nil {
		t.Fatal(err)
	}
	gotCert, err = c.GetCertificate(ctx, certID)
	if err != nil || !reflect.DeepEqual(gotCert.RestartActions, cert.RestartActions) || gotCert.RenewInterval != "45" {
		t.Fatalf("certificate after update %+v, %v", gotCert, err)
	}

	// An empty provider field clears it.
	val.DnsCfAccountId = ""
	if err := c.UpdateValidation(ctx, valID, val); err != nil {
		t.Fatal(err)
	}
	if gotVal, err = c.GetValidation(ctx, valID); err != nil || gotVal.DnsCfAccountId != "" || gotVal.DnsCfToken != "cf-token" {
		t.Fatalf("validation after update %+v, %v", gotVal, err)
	}

	var notFound *errs.NotFoundError
	if _, err := c.GetAccount(ctx, "00000000-0000-0000-0000-000000000000"); !errors.As(err, &notFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestSettings(t *testing.T) {
	c := testController(t)
	ctx := context.Background()

	orig, err := c.SettingsGet(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "status code 404") {
			t.Skip("os-acme-client plugin not installed")
		}
		t.Fatal(err)
	}
	defer func() {
		if _, err := c.SettingsSet(ctx, &orig.AcmeClient); err != nil {
			t.Errorf("restore: %v", err)
		}
	}()

	want := orig.AcmeClient
	want.Settings.LogLevel = "debug"
	want.Settings.RestartTimeout = "300"
	want.Settings.ChallengePort = "43590"
	if res, err := c.SettingsSet(ctx, &want); err != nil || res.Result != "saved" {
		t.Fatalf("set: %+v, %v", res, err)
	}
	got, err := c.SettingsGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s := got.AcmeClient.Settings
	if s.LogLevel != "debug" || s.RestartTimeout != "300" || s.ChallengePort != "43590" || s.Enabled != orig.AcmeClient.Settings.Enabled {
		t.Fatalf("settings read back %+v", s)
	}

	// With the plugin disabled these only report that nothing changed.
	if res, err := c.SettingsFetchCronIntegration(ctx); err != nil || res.Result == "" {
		t.Fatalf("fetch cron integration: %+v, %v", res, err)
	}
	if res, err := c.SettingsFetchHAProxyIntegration(ctx); err != nil || res.Result == "" {
		t.Fatalf("fetch haproxy integration: %+v, %v", res, err)
	}
}
