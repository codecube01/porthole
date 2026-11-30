package singbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Clash is a tiny client for sing-box's clash API.
type Clash struct{ Base string } // "http://" + ClashAddr

// Now returns the outbound currently selected by a group.
func (c Clash) Now(group string) (string, error) {
	cl := http.Client{Timeout: 3 * time.Second}
	resp, err := cl.Get(c.Base + "/proxies/" + url.PathEscape(group))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("clash api: %s", resp.Status)
	}
	var out struct {
		Now string `json:"now"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.Now, nil
}

// Conn is one open connection as the clash API reports it.
type Conn struct {
	Inbound  string    // inbound tag (in-<profile>-<port>)
	Host     string    // destination host name, or its IP when the name is unknown
	Port     string    // destination port
	Network  string    // tcp or udp
	Upload   int64     // bytes sent so far
	Download int64     // bytes received so far
	Start    time.Time // when the connection opened
	Chain    string    // outbound that carries it (last element of chains)
}

// Connections lists the open connections.
func (c Clash) Connections(ctx context.Context) ([]Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/connections", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("clash api: %s", resp.Status)
	}
	var body struct {
		Connections []struct {
			Metadata struct {
				Type            string `json:"type"`
				Network         string `json:"network"`
				Host            string `json:"host"`
				DestinationIP   string `json:"destinationIP"`
				DestinationPort any    `json:"destinationPort"` // a string in sing-box, a number in some clash forks
			} `json:"metadata"`
			Chains   []string  `json:"chains"`
			Upload   int64     `json:"upload"`
			Download int64     `json:"download"`
			Start    time.Time `json:"start"`
		} `json:"connections"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	out := make([]Conn, 0, len(body.Connections))
	for _, x := range body.Connections {
		m := x.Metadata
		conn := Conn{Network: m.Network, Host: m.Host, Upload: x.Upload, Download: x.Download, Start: x.Start}
		if _, tag, ok := strings.Cut(m.Type, "/"); ok {
			conn.Inbound = tag
		} else {
			conn.Inbound = m.Type
		}
		if conn.Host == "" {
			conn.Host = m.DestinationIP
		}
		switch p := m.DestinationPort.(type) {
		case string:
			conn.Port = p
		case float64:
			conn.Port = strconv.Itoa(int(p))
		}
		if len(x.Chains) > 0 {
			conn.Chain = x.Chains[len(x.Chains)-1]
		}
		out = append(out, conn)
	}
	return out, nil
}
