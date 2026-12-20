package caddy

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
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

// TestReverseProxyChain builds every reverse proxy object type, linked the way the
// GUI links them, then reads each back, updates it and deletes in dependency order.
func TestReverseProxyChain(t *testing.T) {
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
				t.Skip("os-caddy plugin not installed")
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

	acl := &AccessList{
		Name:           "tftest",
		ClientIps:      api.SelectedMapList{"192.0.2.0/24", "198.51.100.7"},
		Invert:         "0",
		RequestMatcher: "client_ip",
		Description:    "tf-test-caddy",
	}
	aclID, err := c.AddAccessList(ctx, acl)
	aclID = add("access list", aclID, err, c.DeleteAccessList)

	ba := &BasicAuth{User: "tftest", Password: "s3cretpass", HashAlgorithm: "bcrypt", Description: "tf-test-caddy"}
	baID, err := c.AddBasicAuth(ctx, ba)
	baID = add("basic auth", baID, err, c.DeleteBasicAuth)

	up := &Header{HeaderUpDown: "header_up", HeaderType: "X-Tf-Test", HeaderValue: "a b", Description: "tf-test-caddy"}
	upID, err := c.AddHeader(ctx, up)
	upID = add("header", upID, err, c.DeleteHeader)

	dom := &ReverseProxy{
		Enabled:     "1",
		FromDomain:  "*.tf-test.example.com",
		AccessList:  api.SelectedMap(aclID),
		BasicAuth:   api.SelectedMapList{baID},
		DisableTls:  "0",
		Description: "tf-test-caddy",
	}
	domID, err := c.AddReverseProxy(ctx, dom)
	domID = add("domain", domID, err, c.DeleteReverseProxy)

	sub := &Subdomain{Enabled: "1", Domain: api.SelectedMap(domID), FromDomain: "app.tf-test.example.com", Description: "tf-test-caddy"}
	subID, err := c.AddSubdomain(ctx, sub)
	subID = add("subdomain", subID, err, c.DeleteSubdomain)

	h := &Handle{
		Enabled:         "1",
		Domain:          api.SelectedMap(domID),
		Subdomain:       api.SelectedMap(subID),
		HandleType:      "handle",
		Headers:         api.SelectedMapList{upID},
		HandleDirective: "reverse_proxy",
		ToDomain:        api.SelectedMapListOrdered{"192.0.2.11", "192.0.2.10"},
		ToPort:          "8080",
		HttpTls:         "1",
		LbPolicy:        "first",
		Description:     "tf-test-caddy",
	}
	hID, err := c.AddHandle(ctx, h)
	hID = add("handler", hID, err, c.DeleteHandle)

	gotACL, err := c.GetAccessList(ctx, aclID)
	if err != nil || !reflect.DeepEqual(gotACL.ClientIps, acl.ClientIps) || gotACL.RequestMatcher != "client_ip" {
		t.Fatalf("access list read back %+v, %v", gotACL, err)
	}
	gotBA, err := c.GetBasicAuth(ctx, baID)
	if err != nil || gotBA.User != "tftest" || gotBA.Password != "" {
		t.Fatalf("basic auth read back %+v, %v (password must not be returned)", gotBA, err)
	}
	gotDom, err := c.GetReverseProxy(ctx, domID)
	if err != nil || gotDom.AccessList != api.SelectedMap(aclID) || !reflect.DeepEqual(gotDom.BasicAuth, api.SelectedMapList{baID}) || gotDom.DisableTls != "0" {
		t.Fatalf("domain read back %+v, %v", gotDom, err)
	}
	gotSub, err := c.GetSubdomain(ctx, subID)
	if err != nil || gotSub.Domain != api.SelectedMap(domID) {
		t.Fatalf("subdomain read back %+v, %v", gotSub, err)
	}
	gotH, err := c.GetHandle(ctx, hID)
	if err != nil || gotH.Subdomain != api.SelectedMap(subID) || !reflect.DeepEqual(gotH.ToDomain, h.ToDomain) || gotH.HttpTls != "1" || gotH.LbPolicy != "first" {
		t.Fatalf("handler read back %+v, %v", gotH, err)
	}

	// Upstream order is meaningful (lb_policy first), so it must survive a round trip.
	h.ToDomain = api.SelectedMapListOrdered{"192.0.2.10", "192.0.2.12"}
	h.HttpTls = "2"
	if err := c.UpdateHandle(ctx, hID, h); err != nil {
		t.Fatal(err)
	}
	gotH, err = c.GetHandle(ctx, hID)
	if err != nil || !reflect.DeepEqual(gotH.ToDomain, h.ToDomain) || gotH.HttpTls != "2" {
		t.Fatalf("handler after update %+v, %v", gotH, err)
	}
}

func TestLayer4Chain(t *testing.T) {
	c := testController(t)
	ctx := context.Background()

	key := &Layer4Openvpn{StaticKey: "tf-test-static-key", Description: "tf-test-caddy-ovpn"}
	keyID, err := c.AddLayer4Openvpn(ctx, key)
	if err != nil {
		if strings.Contains(err.Error(), "status code 404") {
			t.Skip("os-caddy plugin not installed")
		}
		t.Fatal(err)
	}
	defer func() {
		if err := c.DeleteLayer4Openvpn(ctx, keyID); err != nil {
			t.Error(err)
		}
	}()

	l4 := &Layer4{
		Enabled:              "1",
		Type:                 "listener_wrappers",
		Protocol:             "tcp",
		Matchers:             "openvpn",
		FromOpenvpnStaticKey: api.SelectedMapList{keyID},
		ToDomain:             api.SelectedMapListOrdered{"192.0.2.21", "192.0.2.20"},
		ToPort:               "1194",
		RemoteIp:             api.SelectedMapList{"192.0.2.0/24"},
		Description:          "tf-test-caddy",
	}
	id, err := c.AddLayer4(ctx, l4)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := c.DeleteLayer4(ctx, id); err != nil {
			t.Error(err)
		}
	}()

	got, err := c.GetLayer4(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sequence == "" {
		t.Errorf("expected OPNsense to assign a sequence")
	}
	if !reflect.DeepEqual(got.FromOpenvpnStaticKey, l4.FromOpenvpnStaticKey) || !reflect.DeepEqual(got.ToDomain, l4.ToDomain) || got.Matchers != "openvpn" {
		t.Fatalf("layer4 read back %+v", got)
	}
}

func TestGeneral(t *testing.T) {
	c := testController(t)
	ctx := context.Background()

	orig, err := c.GeneralGet(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "status code 404") {
			t.Skip("os-caddy plugin not installed")
		}
		t.Fatal(err)
	}
	defer func() {
		if _, err := c.GeneralSet(ctx, &orig.Caddy); err != nil {
			t.Errorf("restore: %v", err)
		}
	}()

	want := orig.Caddy
	want.General.GracePeriod = "15"
	want.General.HttpVersions = api.SelectedMapList{"h1", "h2", "h3"}
	want.General.DisableSuperuser = "1" // www user: OPNsense then requires ports >= 1024
	want.General.HttpPort = "8088"
	want.General.HttpsPort = "8443"
	if res, err := c.GeneralSet(ctx, &want); err != nil || res.Result != "saved" {
		t.Fatalf("set: %+v, %v", res, err)
	}
	got, err := c.GeneralGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	g := got.Caddy.General
	if g.GracePeriod != "15" || !reflect.DeepEqual(g.HttpVersions, want.General.HttpVersions) || g.DisableSuperuser != "1" || g.HttpsPort != "8443" {
		t.Fatalf("general read back %+v", g)
	}
}
