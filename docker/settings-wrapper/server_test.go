// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// newTestEndpoint serves the settings endpoint of the stand-in's node. It
// returns the endpoint's URL and the file the stand-in records to.
func newTestEndpoint(t *testing.T) (url, record string) {
	t.Helper()
	sup, record := newTestSupervisor(t)
	desc := standInDescription(8080)
	server := httptest.NewServer(newHandler(desc, sup, log.New(io.Discard, "", 0)))
	t.Cleanup(server.Close)
	return server.URL + desc.Endpoint.Path, record
}

func getJSON(t *testing.T, url string) (int, string) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if contentType := response.Header.Get("Content-Type"); contentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", contentType)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, strings.TrimSpace(string(body))
}

// sameJSON reports whether two JSON texts hold the same value.
func sameJSON(t *testing.T, got, want string) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal([]byte(got), &a); err != nil {
		t.Fatalf("not JSON: %s", got)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("not JSON: %s", want)
	}
	return reflect.DeepEqual(a, b)
}

func TestGetBeforeTheFirstPutHoldsNoValues(t *testing.T) {
	url, record := newTestEndpoint(t)

	status, body := getJSON(t, url)
	if status != http.StatusOK || body != "{}" {
		t.Errorf("GET answered %d %s, want 200 {}", status, body)
	}
	if lines := recorded(t, record); lines != nil {
		t.Errorf("the tool ran before any PUT: %q", lines)
	}
}

func TestPutAnswersTheValuesInForceAndStartsTheTool(t *testing.T) {
	url, record := newTestEndpoint(t)
	set := `{"level": 3, "mode": "b", "note": "on air"}`

	status, body := putJSON(t, url, set)
	if status != http.StatusOK || !sameJSON(t, body, set) {
		t.Errorf("PUT answered %d %s, want 200 %s", status, body, set)
	}
	waitRecorded(t, record, "start level=3")

	status, body = getJSON(t, url)
	if status != http.StatusOK || !sameJSON(t, body, set) {
		t.Errorf("GET answered %d %s, want 200 %s", status, body, set)
	}
}

func TestLaterPutWithAChangedValueRestartsTheTool(t *testing.T) {
	url, record := newTestEndpoint(t)

	putJSON(t, url, `{"level": 3, "mode": "a"}`)
	waitRecorded(t, record, "start level=3")

	changed := `{"level": 4, "mode": "a"}`
	status, body := putJSON(t, url, changed)
	if status != http.StatusOK || !sameJSON(t, body, changed) {
		t.Errorf("PUT answered %d %s, want 200 %s", status, body, changed)
	}
	waitRecorded(t, record, "start level=3", "signal SIGINT", "start level=4")
}

func TestRefusedPutAnswers422AndAppliesNothing(t *testing.T) {
	url, record := newTestEndpoint(t)
	inForce := `{"level": 3, "mode": "a"}`
	putJSON(t, url, inForce)
	waitRecorded(t, record, "start level=3")

	// One value is good, and it must not be applied either.
	status, body := putJSON(t, url, `{"level": 4, "mode": "z", "gain": 2}`)
	want := `{"errors": {"mode": "must be one of a, b", "gain": "not a setting of this node"}}`
	if status != http.StatusUnprocessableEntity || !sameJSON(t, body, want) {
		t.Errorf("PUT answered %d %s, want 422 %s", status, body, want)
	}

	if _, body := getJSON(t, url); !sameJSON(t, body, inForce) {
		t.Errorf("values in force after a refused PUT: %s, want %s", body, inForce)
	}
	waitRecorded(t, record, "start level=3")
}

func TestRefusedFirstPutStartsNothing(t *testing.T) {
	url, record := newTestEndpoint(t)

	status, body := putJSON(t, url, `{"level": 99, "mode": "a"}`)
	want := `{"errors": {"level": "must be between 0 and 20"}}`
	if status != http.StatusUnprocessableEntity || !sameJSON(t, body, want) {
		t.Errorf("PUT answered %d %s, want 422 %s", status, body, want)
	}
	if _, body := getJSON(t, url); body != "{}" {
		t.Errorf("values in force after a refused first PUT: %s", body)
	}
	if lines := recorded(t, record); lines != nil {
		t.Errorf("the tool ran after a refused PUT: %q", lines)
	}
}

func TestPutWithAnIncompleteSetIsRefused(t *testing.T) {
	url, record := newTestEndpoint(t)

	status, body := putJSON(t, url, `{"level": 3}`)
	want := `{"errors": {"mode": "missing: a PUT carries the complete set of settings"}}`
	if status != http.StatusUnprocessableEntity || !sameJSON(t, body, want) {
		t.Errorf("PUT answered %d %s, want 422 %s", status, body, want)
	}
	if lines := recorded(t, record); lines != nil {
		t.Errorf("the tool ran after a refused PUT: %q", lines)
	}
}

func TestValueTheToolRefusesAnswers422(t *testing.T) {
	url, record := newTestEndpoint(t)

	status, body := putJSON(t, url, `{"level": 13, "mode": "a"}`)
	want := `{"errors": {"level": "the tool cannot do 13"}}`
	if status != http.StatusUnprocessableEntity || !sameJSON(t, body, want) {
		t.Errorf("PUT answered %d %s, want 422 %s", status, body, want)
	}
	if lines := recorded(t, record); lines != nil {
		t.Errorf("the tool ran after a refused PUT: %q", lines)
	}
}

func TestPutWithABodyThatIsNotOneObjectAnswers400(t *testing.T) {
	url, record := newTestEndpoint(t)

	for _, body := range []string{``, `level=3`, `[3, "a"]`, `null`, `"level"`, `{"level": 3, "mode": "a"} {}`} {
		status, answer := putJSON(t, url, body)
		var failed failure
		if err := json.Unmarshal([]byte(answer), &failed); err != nil || failed.Error == "" {
			t.Errorf("PUT %q answered %s, want an error message", body, answer)
		}
		if status != http.StatusBadRequest {
			t.Errorf("PUT %q answered %d, want 400", body, status)
		}
	}
	if lines := recorded(t, record); lines != nil {
		t.Errorf("the tool ran: %q", lines)
	}
}

func TestEndpointTakesOnlyGetAndPutAtItsPath(t *testing.T) {
	url, _ := newTestEndpoint(t)

	for _, method := range []string{http.MethodPost, http.MethodPatch, http.MethodDelete} {
		request, err := http.NewRequest(method, url, strings.NewReader(`{"level": 3, "mode": "a"}`))
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET, PUT" {
			t.Errorf("%s answered %d, Allow %q; want 405, Allow GET, PUT", method, response.StatusCode, response.Header.Get("Allow"))
		}
	}

	for _, other := range []string{url + "/", url + "/level", strings.TrimSuffix(url, "/settings") + "/"} {
		response, err := http.Get(other)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s answered %d, want 404", other, response.StatusCode)
		}
	}
}
