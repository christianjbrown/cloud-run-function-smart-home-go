package routing

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

type namedProvider string

func (p namedProvider) GetData(*http.Request) (any, error) {
	return string(p), nil
}

func TestGetDataRoutesByPath(t *testing.T) {
	router := NewPathRouter(namedProvider("bundle"), namedProvider("range"), "sample-service")

	cases := map[string]any{
		"/":                                    "bundle",
		"":                                     "bundle",
		"/sample-service":                      "bundle",
		"/sample-service/":                     "bundle",
		"/history/range/3600/7200":             "range",
		"/sample-service/history/range/0/3600": "range",
	}
	for path, want := range cases {
		got, err := router.GetData(httptest.NewRequest(http.MethodGet, "http://example.com"+path, nil))
		if err != nil || got != want {
			t.Errorf("%q: got %v %v", path, got, err)
		}
	}
}

func TestGetDataRefusesOtherPaths(t *testing.T) {
	router := NewPathRouter(namedProvider("bundle"), namedProvider("range"), "")

	for _, path := range []string{"/daily-1-month", "/history/daily-1-month", "/sample-service", "/history", "/history/", "/history/range/3600", "/history/range/a/b"} {
		_, err := router.GetData(httptest.NewRequest(http.MethodGet, path, nil))

		var badRequest *cloudrunfunction.BadRequestError
		if !errors.As(err, &badRequest) || badRequest.Error() != ErrorInvalidPath {
			t.Errorf("%q: got %v", path, err)
		}
	}
}
