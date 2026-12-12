package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLiveAndReady(t *testing.T) {
	h := &Handler{Version: "test", Ready: func(context.Context) error { return nil }}
	srv := httptest.NewServer(h)
	defer srv.Close()

	for _, path := range []string{"/live", "/ready"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s status = %d", path, resp.StatusCode)
		}
	}
	if err := Check(context.Background(), srv.URL+"/ready"); err != nil {
		t.Errorf("Check failed: %v", err)
	}
}

func TestReadyReportsFailure(t *testing.T) {
	h := &Handler{Version: "test", Ready: func(context.Context) error { return errors.New("database down") }}
	srv := httptest.NewServer(h)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/ready")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d", resp.StatusCode)
	}
	if err := Check(context.Background(), srv.URL+"/ready"); err == nil {
		t.Error("Check accepted an unhealthy service")
	}
}

func TestUnknownPathAndMethod(t *testing.T) {
	h := &Handler{Version: "test"}
	srv := httptest.NewServer(h)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown path status = %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/live", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d", resp.StatusCode)
	}
}

func TestCheckFailsForUnreachableService(t *testing.T) {
	if err := Check(context.Background(), "http://127.0.0.1:1/ready"); err == nil {
		t.Error("unreachable service accepted")
	}
}
