package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// apiClient is used for the small JSON documents of the API. It must not be
// used for media downloads, as its timeout includes reading the whole body.
var apiClient = &http.Client{Timeout: 60 * time.Second}

// getJSON fetches url and decodes the JSON response into v.
func getJSON(url string, v interface{}) error {
	r, err := apiClient.Get(url)
	if err != nil {
		return err
	}
	defer r.Body.Close()

	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: bad status: %s", url, r.Status)
	}
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return fmt.Errorf("GET %s: invalid response: %w", url, err)
	}
	return nil
}
