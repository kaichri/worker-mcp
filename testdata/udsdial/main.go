// Command udsdial sends one raw HTTP request over the adapter's Unix domain
// socket and prints the status and the body.
//
// It exists only for the offline container qualification: the negative cases of
// the control channel are exercised from a container that is neither the core
// nor the adapter. It is built into the qualification image only.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	socket := flag.String("socket", "/run/worker-qoder/adapter.sock", "control channel socket")
	method := flag.String("method", "GET", "HTTP method")
	path := flag.String("path", "/v1/hello", "request path")
	secretFile := flag.String("secret-file", "", "file with the bearer secret")
	auth := flag.String("auth", "", "explicit bearer value")
	noAuth := flag.Bool("no-auth", false, "send no authorization header")
	body := flag.String("body", "", "request body")
	pad := flag.Int("pad", 0, "append this many filler characters to the body")
	timeout := flag.Duration("timeout", 20*time.Second, "request timeout")
	flag.Parse()

	payload := *body
	if *pad > 0 {
		payload += strings.Repeat("a", *pad)
	}

	bearer := *auth
	if *secretFile != "" {
		raw, err := os.ReadFile(*secretFile)
		if err != nil {
			fmt.Println("error=secret file not readable")
			os.Exit(2)
		}
		bearer = strings.TrimSpace(string(raw))
	}

	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", *socket)
		},
	}
	client := &http.Client{Transport: transport, Timeout: *timeout}
	req, err := http.NewRequest(*method, "http://adapter"+*path, strings.NewReader(payload))
	if err != nil {
		fmt.Println("error=request not usable")
		os.Exit(2)
	}
	req.Header.Set("Content-Type", "application/json")
	if !*noAuth {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("error=" + err.Error())
		os.Exit(1)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		fmt.Println("error=body not readable")
		os.Exit(1)
	}
	fmt.Printf("status=%d\nbody=%s\n", resp.StatusCode, strings.TrimSpace(string(raw)))
}
