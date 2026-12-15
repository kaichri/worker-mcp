// Command qual drives real worker_execute orders through the running MCP
// HTTP endpoint of a worker-mcp binary and reports throughput and latency
// percentiles. One MCP session per worker goroutine, one order per request.
//
// Configuration comes from the environment:
//
//	TARGET       MCP endpoint, default http://127.0.0.1:8080/mcp
//	TOKEN        bearer token of the client entry in WORKER_TOKENS
//	DURATION_MS  load phase length, default 60000
//	CONCURRENCY  parallel MCP sessions, default 8
//
// Exit status is 3 when any request failed, so harnesses can fail on it.
// See README.md in this directory for the full measurement procedure.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type rpcMsg struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type callResult struct {
	IsError bool `json:"isError"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

type workerStat struct {
	ok, err   int
	latencies []float64
}

func atoi(k string, d int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return d
}

func parseRPC(resp *http.Response) (*rpcMsg, error) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	payload := body
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		payload = nil
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(line, "data:") {
				payload = []byte(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
		if payload == nil {
			return nil, fmt.Errorf("no data line in SSE reply (status %d)", resp.StatusCode)
		}
	}
	var msg rpcMsg
	if err := json.Unmarshal(payload, &msg); err != nil {
		return nil, fmt.Errorf("bad rpc payload (status %d): %w", resp.StatusCode, err)
	}
	return &msg, nil
}

func post(client *http.Client, target, token, sid string, body []byte) (*http.Response, error) {
	req, err := http.NewRequest("POST", target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if sid != "" {
		req.Header.Set("Mcp-Session-Id", sid)
	}
	return client.Do(req)
}

func openSession(client *http.Client, target, token string) (string, error) {
	init, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-11-25",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "qual-driver", "version": "0"},
		},
	})
	resp, err := post(client, target, token, "", init)
	if err != nil {
		return "", err
	}
	sid := resp.Header.Get("Mcp-Session-Id")
	msg, err := parseRPC(resp)
	resp.Body.Close()
	if err != nil {
		return "", err
	}
	if msg.Error != nil {
		return "", fmt.Errorf("initialize rpc error %d", msg.Error.Code)
	}
	note, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	nresp, err := post(client, target, token, sid, note)
	if err != nil {
		return "", err
	}
	_, _ = io.Copy(io.Discard, nresp.Body)
	nresp.Body.Close()
	return sid, nil
}

func main() {
	target := os.Getenv("TARGET")
	if target == "" {
		target = "http://127.0.0.1:8080/mcp"
	}
	token := os.Getenv("TOKEN")
	runMS := atoi("DURATION_MS", 60000)
	workers := atoi("CONCURRENCY", 8)

	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: workers * 2},
	}

	var mu sync.Mutex
	stats := make([]workerStat, workers)
	deadline := time.Now().Add(time.Duration(runMS) * time.Millisecond)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			sid, err := openSession(client, target, token)
			if err != nil {
				fmt.Printf("worker %d: session failed: %v\n", w, err)
				mu.Lock()
				stats[w].err++
				mu.Unlock()
				return
			}
			n := 0
			for time.Now().Before(deadline) {
				n++
				body, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0", "id": n + 1, "method": "tools/call",
					"params": map[string]any{
						"name": "worker_execute",
						"arguments": map[string]any{
							"request_id":        fmt.Sprintf("qual-%d-%d", w, n),
							"task":              "synthetic load probe",
							"cloud_allowed":     true,
							"data_class":        "synthetic",
							"timeout_ms":        5000,
							"max_output_tokens": 256,
						},
					},
				})
				start := time.Now()
				resp, err := post(client, target, token, sid, body)
				lat := time.Since(start).Seconds() * 1000
				if err != nil {
					mu.Lock()
					stats[w].err++
					mu.Unlock()
					continue
				}
				msg, perr := parseRPC(resp)
				resp.Body.Close()
				ok := perr == nil && msg.Error == nil
				if ok {
					var cr callResult
					if json.Unmarshal(msg.Result, &cr) == nil && cr.IsError {
						ok = false
					}
				}
				mu.Lock()
				if ok {
					stats[w].ok++
				} else {
					stats[w].err++
				}
				stats[w].latencies = append(stats[w].latencies, lat)
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()

	okT, errT := 0, 0
	var all []float64
	for _, s := range stats {
		okT += s.ok
		errT += s.err
		all = append(all, s.latencies...)
	}
	sort.Float64s(all)
	pct := func(p float64) float64 {
		if len(all) == 0 {
			return 0
		}
		return all[int(p*float64(len(all)-1))]
	}
	avg := 0.0
	for _, v := range all {
		avg += v
	}
	if len(all) > 0 {
		avg /= float64(len(all))
	}
	secs := float64(runMS) / 1000
	fmt.Printf("DRIVER_RESULT requests=%d errors=%d rps=%.1f latency_ms_avg=%.2f p50=%.2f p95=%.2f max=%.2f\n",
		okT, errT, float64(okT)/secs, avg, pct(0.5), pct(0.95), pct(1.0))
	if errT > 0 {
		os.Exit(3)
	}
}
