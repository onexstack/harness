// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
)

// Client talks to a supervisor.
//
// It satisfies service.Supervisor, which is what lets the one-shot commands
// consult a running `compose up` without the domain layer knowing what a socket is.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// Dial connects to a supervisor listening on a unix socket.
func Dial(socket string) *Client {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
	}
	return &Client{base: "http://unix", http: &http.Client{Transport: tr}}
}

// DialTCP connects to a supervisor listening on a port.
func DialTCP(addr, token string) *Client {
	return &Client{base: "http://" + addr, token: token, http: &http.Client{}}
}

// Reachable dials a checkout's supervisor, and reports that there is none when
// there is none.
//
// # Why this asks a question rather than opening the socket
//
// A socket file outlives the process that made it. Connecting to it succeeds
// against a supervisor that was killed a week ago — the connect is accepted and
// then closed — so the only evidence that one is there is an answer to a
// request. Callers use this to decide whether to consult a supervisor at all,
// and getting it wrong in the optimistic direction means every `compose ls` waits
// for a connection timeout.
func Reachable(cfg *service.Config) (*Client, error) {
	path, err := SocketPath(KeyFor(cfg))
	if err != nil {
		return nil, err
	}
	if _, err := net.DialTimeout("unix", path, 200*time.Millisecond); err != nil {
		return nil, err
	}
	c := Dial(path)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := c.health(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// Processes reports what the supervisor sees.
func (c *Client) Processes() ([]Process, error) {
	var out []Process
	if err := c.get(context.Background(), "/v1/processes", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Stop takes one process down and waits for it to be gone, which is what the
// endpoint answers on.
func (c *Client) Stop(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return c.post(ctx, "/v1/processes/"+url.PathEscape(name)+"/stop", nil)
}

// Restart takes one process down and brings it back.
func (c *Client) Restart(name string) error {
	return c.post(context.Background(), "/v1/processes/"+url.PathEscape(name)+"/restart", nil)
}

// Log reads a process's recent output from the supervisor's ring buffer.
func (c *Client) Log(name string, tail int) ([]string, error) {
	var out struct {
		Lines []string `json:"lines"`
	}
	q := "/v1/processes/" + url.PathEscape(name) + "/log?tail=" + strconv.Itoa(tail)
	if err := c.get(context.Background(), q, &out); err != nil {
		return nil, err
	}
	return out.Lines, nil
}

// State is the whole project.
func (c *Client) State() (*State, error) {
	var out State
	if err := c.get(context.Background(), "/v1/state", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Project asks what is supervised and since when.
func (c *Client) Project() (*Project, error) {
	var out Project
	if err := c.get(context.Background(), "/v1/project", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Graph asks for the dependency graph.
func (c *Client) Graph() (*Graph, error) {
	var out Graph
	if err := c.get(context.Background(), "/v1/graph", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Ports asks what the machine says one process is listening on.
func (c *Client) Ports(name string) (*Ports, error) {
	var out Ports
	if err := c.get(context.Background(), "/v1/processes/"+url.PathEscape(name)+"/ports", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Signal sends one named signal to a process.
func (c *Client) Signal(name, signal string) error {
	body, err := json.Marshal(signalBody{Signal: signal})
	if err != nil {
		return err
	}
	return c.postBody(context.Background(), "/v1/processes/"+url.PathEscape(name)+"/signal", body, nil)
}

// Pause stops one process from being scheduled, without taking it down.
func (c *Client) Pause(name string) error {
	return c.post(context.Background(), "/v1/processes/"+url.PathEscape(name)+"/pause", nil)
}

// Unpause lets a paused process run again.
func (c *Client) Unpause(name string) error {
	return c.post(context.Background(), "/v1/processes/"+url.PathEscape(name)+"/unpause", nil)
}

// ForgetLog throws away what the supervisor is holding for one process.
func (c *Client) ForgetLog(name string) error {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete,
		c.base+"/v1/processes/"+url.PathEscape(name)+"/log", nil)
	if err != nil {
		return err
	}
	return c.do(req, nil)
}

// Raw is one endpoint's body, for the command that exists to show it.
func (c *Client) Raw(method, path, body string) ([]byte, error) {
	var rdr io.Reader
	if body != "" {
		rdr = bytes.NewReader([]byte(body))
	}
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+path, rdr)
	if err != nil {
		return nil, err
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return out, fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, firstLine(out))
	}
	return out, nil
}

func (c *Client) health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/v1/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz answered %s", resp.Status)
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, into)
}

func (c *Client) post(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, into)
}

// postBody is post with a JSON body, for the one endpoint that takes one.
func (c *Client) postBody(ctx context.Context, path string, body []byte, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, into)
}

func (c *Client) do(req *http.Request, into any) error {
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s: %s", resp.Status, errorFrom(body))
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(body, into)
}

// errorFrom pulls the message out of an error body, falling back to the raw
// bytes so that a response from something that is not this server is still
// reported rather than becoming an empty error.
func errorFrom(body []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &e); err == nil && e.Error != "" {
		return e.Error
	}
	return firstLine(body)
}

func firstLine(b []byte) string {
	s := string(bytes.TrimSpace(b))
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}
