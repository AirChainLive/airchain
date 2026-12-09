// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
)

// maxBody bounds a PUT body. A set of settings is small.
const maxBody = 1 << 20

// newHandler serves the settings endpoint of node-manifest.md section 8.2 at
// the path the description names.
//
//	GET  answers 200 with the values in force, keyed by setting id.
//	PUT  carries the complete set. It answers 200 with the values in force,
//	     or 422 with { "errors": { "<id>": "<reason>" } } and applies nothing.
func newHandler(desc *description, sup *supervisor, logger *log.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != desc.Endpoint.Path {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			answer(w, http.StatusOK, sup.values())
		case http.MethodPut:
			put(w, r, desc, sup, logger)
		default:
			w.Header().Set("Allow", "GET, PUT")
			answer(w, http.StatusMethodNotAllowed, failure{"the settings endpoint takes GET and PUT"})
		}
	})
}

func put(w http.ResponseWriter, r *http.Request, desc *description, sup *supervisor, logger *log.Logger) {
	values, err := readObject(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		logger.Printf("PUT refused: %v", err)
		answer(w, http.StatusBadRequest, failure{err.Error()})
		return
	}

	refused := desc.validate(values)
	if len(refused) == 0 {
		refused, err = sup.apply(values)
	}
	switch {
	case err != nil:
		logger.Printf("PUT failed: %v", err)
		answer(w, http.StatusInternalServerError, failure{err.Error()})
	case len(refused) > 0:
		logger.Printf("PUT refused, nothing applied: %s", reasons(refused))
		answer(w, http.StatusUnprocessableEntity, refusal{refused})
	default:
		answer(w, http.StatusOK, sup.values())
	}
}

// refusal is the 422 body: the reason for every refused value, by setting id.
type refusal struct {
	Errors map[string]string `json:"errors"`
}

// failure is the body of an answer that is about the request or the node as
// a whole, not about one setting.
type failure struct {
	Error string `json:"error"`
}

// readObject reads a body that is one JSON object and nothing else.
func readObject(body io.Reader) (map[string]any, error) {
	decoder := json.NewDecoder(body)
	var values map[string]any
	if err := decoder.Decode(&values); err != nil || values == nil {
		return nil, errors.New("the body must be a JSON object keyed by setting id")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("the body must be one JSON object and nothing else")
	}
	return values, nil
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(body)
}

func reasons(refused map[string]string) string {
	parts := make([]string, 0, len(refused))
	for id, reason := range refused {
		parts = append(parts, id+": "+reason)
	}
	sort.Strings(parts)
	return strings.Join(parts, "; ")
}
