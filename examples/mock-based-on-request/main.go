package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	urlpkg "net/url"
	"os"
	"sync"
	"sync/atomic"
)

func main() {
	initServer()
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func initServer() {
	http.HandleFunc("/do", Do)
}

func Do(w http.ResponseWriter, r *http.Request) {
	params1 := urlpkg.Values{"key": []string{"value1"}}.Encode()
	params2 := urlpkg.Values{"key": []string{"value2"}}.Encode()
	params3 := urlpkg.Values{"value": []string{"3"}}.Encode()
	params4 := urlpkg.Values{"value": []string{"4"}}.Encode()

	doRequest := func(params string, method string, reqBody []byte) (int64, error) {
		url := fmt.Sprintf("http://%s/request?%s", os.Getenv("BACKEND_ADDR"), params)

		req, err := http.NewRequest(method, url, bytes.NewReader(reqBody))
		if err != nil {
			return 0, fmt.Errorf("failed to build request: %w", err)
		}

		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, err
		}
		if res.StatusCode != http.StatusOK {
			return 0, fmt.Errorf("backend response status code %d", res.StatusCode)
		}
		body, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil {
			return 0, fmt.Errorf("cannot read response body %w", err)
		}
		var resp struct {
			Value int64 `json:"value"`
		}
		err = json.Unmarshal(body, &resp)
		if err != nil {
			return 0, fmt.Errorf("cannot unmarshal response body %w", err)
		}
		return resp.Value, nil
	}

	var (
		total      int64
		wg         sync.WaitGroup
		errMu      sync.Mutex
		requestErr error
	)

	startRequest := func(params, method string, reqBody []byte) {
		wg.Go(func() {
			v, err := doRequest(params, method, reqBody)
			atomic.AddInt64(&total, v)
			if err != nil {
				errMu.Lock()
				if requestErr == nil {
					requestErr = err
				}
				errMu.Unlock()
			}
		})
	}

	startRequest(params1, http.MethodGet, nil)
	startRequest(params2, http.MethodGet, nil)
	startRequest(params3, http.MethodGet, nil)
	startRequest(params4, http.MethodPost, []byte(`{"data":{"value": 10}}`))
	wg.Wait()

	if requestErr != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, requestErr.Error())
		return
	}
	_, _ = fmt.Fprintf(w, `{"total":%v}`, total)
}
