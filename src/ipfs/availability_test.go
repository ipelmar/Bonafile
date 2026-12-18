package ipfs

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type availabilityTransport func(*http.Request) (*http.Response, error)

func (transport availabilityTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestFindProvidersReadsDistinctProviderEvents(t *testing.T) {
	client := &http.Client{Transport: availabilityTransport(func(request *http.Request) (*http.Response, error) {
		if request.URL.Path != "/api/v0/routing/findprovs" || request.URL.Query().Get("num-providers") != "20" {
			t.Fatalf("unexpected routing request: %s", request.URL)
		}
		body := `{"Type":1,"Responses":[{"ID":"nearby"}]}
{"Type":4,"Responses":[{"ID":"provider-one"},{"ID":"provider-two"}]}
{"Type":4,"Responses":[{"ID":"provider-two"}]}
{"Type":3,"Extra":"lookup interrupted"}
`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	node, err := NewKubo("http://127.0.0.1:5001", client)
	if err != nil {
		t.Fatal(err)
	}
	peers, err := node.FindProviders(t.Context(), "TestCID", 20)
	if len(peers) != 2 || err == nil {
		t.Fatalf("want two distinct providers and a partial result, got %v, %v", peers, err)
	}
	if _, counted := peers["nearby"]; counted {
		t.Fatal("a routing response was counted as a provider")
	}
}
