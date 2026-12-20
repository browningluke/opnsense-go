package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReconfigureService(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"ok", `{"status":"ok"}`, false},
		{"wireguard result", `{"result":"ok"}`, false},
		{"disabled service already stopped (26.7.6+)", `{"status":"failed","status_msg":"Service \"ipsec\" failed to stop."}`, false},
		{"start failure", `{"status":"failed","status_msg":"Service \"ipsec\" failed to start."}`, true},
		{"reload failure", `{"status":"failed","status_msg":"Service \"unbound\" failed to reload."}`, true},
		{"plain failure", `{"status":"failed"}`, true},
		{"unknown", `{}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			c := NewClient(Options{Uri: srv.URL, APIKey: "k", APISecret: "s", MaxRetries: 1, MinBackoff: 1, MaxBackoff: 1})
			err := c.ReconfigureService(context.Background(), "/test/service/reconfigure")
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// Unbound's reconfigure can return ok with the daemon left stopped; the client
// then waits for it, starts it once, and fails if it still won't run.
func TestReconfigureServiceEnsuresUnboundRunning(t *testing.T) {
	serviceStatusPollInterval = time.Millisecond
	cases := []struct {
		name      string
		endpoint  string
		statuses  []string // status replies in order; the last one repeats
		wantStart int
		wantErr   bool
	}{
		{"running", "/unbound/service/reconfigure", []string{"running"}, 0, false},
		{"disabled", "/unbound/service/reconfigure", []string{"disabled"}, 0, false},
		{"comes up while polling", "/unbound/service/reconfigure", []string{"stopped", "stopped", "running"}, 0, false},
		{"started after staying stopped", "/unbound/service/reconfigure", append(stopped(serviceStatusPolls), "running"), 1, false},
		{"never runs", "/unbound/service/reconfigure", []string{"stopped"}, 1, true},
		{"other services are not checked", "/test/service/reconfigure", []string{"stopped"}, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			polls, starts := 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/reconfigure"):
					_, _ = w.Write([]byte(`{"status":"ok"}`))
				case strings.HasSuffix(r.URL.Path, "/start"):
					starts++
					_, _ = w.Write([]byte(`{"response":"OK"}`))
				case strings.HasSuffix(r.URL.Path, "/status"):
					s := tc.statuses[min(polls, len(tc.statuses)-1)]
					polls++
					_, _ = w.Write([]byte(`{"status":"` + s + `"}`))
				}
			}))
			defer srv.Close()

			c := NewClient(Options{Uri: srv.URL, APIKey: "k", APISecret: "s", MaxRetries: 1, MinBackoff: 1, MaxBackoff: 1})
			err := c.ReconfigureService(context.Background(), tc.endpoint)
			if (err != nil) != tc.wantErr || starts != tc.wantStart {
				t.Fatalf("err = %v (wantErr %v), starts = %d (want %d)", err, tc.wantErr, starts, tc.wantStart)
			}
			if !strings.HasPrefix(tc.endpoint, "/unbound/") && polls != 0 {
				t.Fatalf("status polled %d times for %s", polls, tc.endpoint)
			}
		})
	}
}

func stopped(n int) []string {
	s := make([]string, n)
	for i := range s {
		s[i] = "stopped"
	}
	return s
}

// A settings resource applies its change with a standalone ReconfigureService
// while other resources' CRUD calls reconfigure the same service. OPNsense runs
// overlapping service actions in parallel (two os-caddy starts leave two
// daemons), so the client must never have two reconfigures in flight.
func TestReconfigureServiceSerialised(t *testing.T) {
	var inFlight, maxInFlight atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			m := maxInFlight.Load()
			if n <= m || maxInFlight.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/reconfigure") {
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":"saved","uuid":"u"}`))
	}))
	defer srv.Close()

	c := NewClient(Options{Uri: srv.URL, APIKey: "k", APISecret: "s", MaxRetries: 1, MinBackoff: 1, MaxBackoff: 1})
	opts := ReqOpts{AddEndpoint: "/test/item/add", ReconfigureEndpoint: "/test/service/reconfigure", Monad: "item"}
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := c.ReconfigureService(ctx, "/test/service/reconfigure"); err != nil {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := Add(c, ctx, opts, &struct{}{}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := maxInFlight.Load(); got != 1 {
		t.Fatalf("%d requests were in flight at once, want 1", got)
	}
}
