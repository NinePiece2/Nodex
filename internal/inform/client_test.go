package inform

import (
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientPostEncodesPacketAndReturnsPendingAdoption(t *testing.T) {
	key, _ := hex.DecodeString("ba86f2bbe107c7c57eb5f2690775c712")
	wantMAC, _ := hex.DecodeString("02005e202240")
	payload := []byte(`{"model":"US48PRO"}`)
	checked := make(chan error, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-binary" {
			checked <- errTestRequest
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		packet, err := io.ReadAll(r.Body)
		if err != nil {
			checked <- err
			return
		}
		info, decoded, err := Decode(packet, key)
		if err != nil {
			checked <- err
			return
		}
		if string(decoded) != string(payload) || string(info.MAC[:]) != string(wantMAC) {
			checked <- errTestRequest
			return
		}
		checked <- nil
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client, err := NewClient(server.URL+"/inform", "02:00:5e:20:22:40", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Post(context.Background(), payload, key)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.StatusCode)
	}
	if err := <-checked; err != nil {
		t.Fatal(err)
	}
}

var errTestRequest = requestError("unexpected inform request")

type requestError string

func (e requestError) Error() string { return string(e) }
