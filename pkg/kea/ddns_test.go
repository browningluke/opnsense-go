package kea

import (
	"context"
	"os"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

func newDdnsTestController() Controller {
	return Controller{Api: api.NewClient(api.Options{
		Uri:           os.Getenv("OPNSENSE_URI"),
		APIKey:        os.Getenv("OPNSENSE_API_KEY"),
		APISecret:     os.Getenv("OPNSENSE_API_SECRET"),
		AllowInsecure: true,
		MaxBackoff:    30,
		MinBackoff:    1,
		MaxRetries:    4,
	})}
}

func TestSettingsDdns(t *testing.T) {
	controller := newDdnsTestController()
	ctx := context.Background()

	respGet, err := controller.SettingsDdnsGet(ctx)
	if err != nil {
		t.Fatalf("SettingsDdnsGet failed: %v", err)
	}
	t.Logf("SettingsDdnsGet (initial): %+v", respGet)
	if respGet.Ddns.General.ServerIp == "" || respGet.Ddns.General.ServerPort == "" {
		t.Fatal("Expected general.server_ip and general.server_port to be set")
	}

	orig := respGet.Ddns

	updated := orig
	updated.General.ServerPort = "53002"
	respSet, err := controller.SettingsDdnsUpdate(ctx, &updated)
	if err != nil {
		t.Fatalf("SettingsDdnsUpdate failed: %v", err)
	}
	if respSet.Result != "saved" {
		t.Fatalf("Expected result 'saved', got %q", respSet.Result)
	}

	respGet, err = controller.SettingsDdnsGet(ctx)
	if err != nil {
		t.Fatalf("SettingsDdnsGet (after update) failed: %v", err)
	}
	if respGet.Ddns.General.ServerPort != "53002" {
		t.Fatalf("server_port not updated; got %q, want %q", respGet.Ddns.General.ServerPort, "53002")
	}

	if _, err := controller.SettingsDdnsUpdate(ctx, &orig); err != nil {
		t.Fatalf("SettingsDdnsUpdate (restore) failed: %v", err)
	}
	respGet, err = controller.SettingsDdnsGet(ctx)
	if err != nil {
		t.Fatalf("SettingsDdnsGet (after restore) failed: %v", err)
	}
	if respGet.Ddns.General.ServerPort != orig.General.ServerPort {
		t.Fatalf("server_port not restored; got %q, want %q", respGet.Ddns.General.ServerPort, orig.General.ServerPort)
	}
}

func TestSubnetV4Ddns(t *testing.T) {
	controller := newDdnsTestController()
	ctx := context.Background()

	subnet := &SubnetV4{
		Subnet:                     "192.168.201.0/24",
		Pools:                      "192.168.201.100 - 192.168.201.200",
		MatchClientId:              "1",
		OptionDataAutoCollect:      "0",
		DdnsForwardZone:            ptr("test.example.com"),
		DdnsReverseZone:            ptr("201.168.192.in-addr.arpa"),
		DdnsQualifyingSuffix:       ptr("test.example.com"),
		DdnsDnsServer:              ptr("127.0.0.1"),
		DdnsDnsPort:                ptr("53530"),
		DdnsDomainKeyName:          ptr("test-key"),
		DdnsDomainKeySecret:        ptr("c2VjcmV0LXNlY3JldC1zZWNyZXQ="),
		DdnsDomainKeyAlgorithm:     ptr(api.SelectedMap("hmac-sha512")),
		DdnsOverrideNoUpdate:       ptr("1"),
		DdnsOverrideClientUpdate:   ptr("1"),
		DdnsUpdateOnRenew:          ptr("0"),
		DdnsConflictResolutionMode: ptr(api.SelectedMap("no-check-with-dhcid")),
		Description:                "Test Kea DHCPv4 Subnet DDNS",
	}

	key, err := controller.AddSubnetV4(ctx, subnet)
	if err != nil {
		t.Fatalf("Failed to add SubnetV4: %v", err)
	}
	t.Cleanup(func() {
		if err := controller.DeleteSubnetV4(ctx, key); err != nil {
			t.Errorf("Failed to delete SubnetV4: %v", err)
		}
	})

	got, err := controller.GetSubnetV4(ctx, key)
	if err != nil {
		t.Fatalf("Failed to get SubnetV4: %v", err)
	}

	checks := map[string][2]string{
		"ddns_forward_zone":             {deref(got.DdnsForwardZone), deref(subnet.DdnsForwardZone)},
		"ddns_reverse_zone":             {deref(got.DdnsReverseZone), deref(subnet.DdnsReverseZone)},
		"ddns_qualifying_suffix":        {deref(got.DdnsQualifyingSuffix), deref(subnet.DdnsQualifyingSuffix)},
		"ddns_dns_server":               {deref(got.DdnsDnsServer), deref(subnet.DdnsDnsServer)},
		"ddns_dns_port":                 {deref(got.DdnsDnsPort), deref(subnet.DdnsDnsPort)},
		"ddns_domain_key_name":          {deref(got.DdnsDomainKeyName), deref(subnet.DdnsDomainKeyName)},
		"ddns_domain_key_secret":        {deref(got.DdnsDomainKeySecret), deref(subnet.DdnsDomainKeySecret)},
		"ddns_domain_key_algorithm":     {string(deref(got.DdnsDomainKeyAlgorithm)), string(deref(subnet.DdnsDomainKeyAlgorithm))},
		"ddns_override_no_update":       {deref(got.DdnsOverrideNoUpdate), deref(subnet.DdnsOverrideNoUpdate)},
		"ddns_override_client_update":   {deref(got.DdnsOverrideClientUpdate), deref(subnet.DdnsOverrideClientUpdate)},
		"ddns_update_on_renew":          {deref(got.DdnsUpdateOnRenew), deref(subnet.DdnsUpdateOnRenew)},
		"ddns_conflict_resolution_mode": {string(deref(got.DdnsConflictResolutionMode)), string(deref(subnet.DdnsConflictResolutionMode))},
	}
	for field, v := range checks {
		if v[0] != v[1] {
			t.Errorf("%s mismatch: got %q, want %q", field, v[0], v[1])
		}
	}

	// Older callers leave the new fields nil: an update must keep them.
	if err := controller.UpdateSubnetV4(ctx, key, &SubnetV4{
		Subnet:                subnet.Subnet,
		Pools:                 subnet.Pools,
		MatchClientId:         subnet.MatchClientId,
		OptionDataAutoCollect: subnet.OptionDataAutoCollect,
		Description:           "Test Kea DHCPv4 Subnet DDNS (old caller)",
	}); err != nil {
		t.Fatalf("Failed to update SubnetV4 without DDNS fields: %v", err)
	}
	got, err = controller.GetSubnetV4(ctx, key)
	if err != nil {
		t.Fatalf("Failed to get SubnetV4 after update: %v", err)
	}
	if deref(got.DdnsQualifyingSuffix) != "test.example.com" || deref(got.DdnsDomainKeySecret) == "" {
		t.Errorf("an update without DDNS fields cleared them: %+v", got)
	}

	// Clearing the DDNS settings must round-trip as empty values.
	for _, f := range []**string{&subnet.DdnsForwardZone, &subnet.DdnsReverseZone, &subnet.DdnsQualifyingSuffix, &subnet.DdnsDnsServer,
		&subnet.DdnsDnsPort, &subnet.DdnsDomainKeyName, &subnet.DdnsDomainKeySecret} {
		*f = ptr("")
	}
	subnet.DdnsDomainKeyAlgorithm = ptr(api.SelectedMap(""))
	subnet.DdnsConflictResolutionMode = ptr(api.SelectedMap(""))
	if err := controller.UpdateSubnetV4(ctx, key, subnet); err != nil {
		t.Fatalf("Failed to update SubnetV4: %v", err)
	}
	got, err = controller.GetSubnetV4(ctx, key)
	if err != nil {
		t.Fatalf("Failed to get SubnetV4 after update: %v", err)
	}
	if deref(got.DdnsForwardZone) != "" || deref(got.DdnsDomainKeySecret) != "" || deref(got.DdnsConflictResolutionMode) != "" {
		t.Errorf("DDNS fields not cleared: %+v", got)
	}
}

func ptr[T any](v T) *T { return &v }

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
