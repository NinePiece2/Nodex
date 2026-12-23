package inform

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	endpoint string
	mac      []byte
	http     *http.Client
}

type Response struct {
	StatusCode int
	Status     string
	Body       []byte
}

func NewClient(endpoint, mac string, timeout time.Duration) (*Client, error) {
	macBytes, err := hex.DecodeString(strings.ReplaceAll(mac, ":", ""))
	if err != nil || len(macBytes) != 6 {
		return nil, errors.New("device MAC must be a valid six-byte MAC address")
	}
	if _, err := url.ParseRequestURI(endpoint); err != nil {
		return nil, fmt.Errorf("invalid controller endpoint: %w", err)
	}
	if timeout <= 0 {
		return nil, errors.New("HTTP timeout must be positive")
	}
	return &Client{
		endpoint: endpoint,
		mac:      macBytes,
		http:     &http.Client{Timeout: timeout},
	}, nil
}

func (c *Client) Post(ctx context.Context, payload, key []byte) (Response, error) {
	packet, err := Encode(payload, c.mac, key)
	if err != nil {
		return Response{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(packet))
	if err != nil {
		return Response{}, fmt.Errorf("create inform request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-binary")
	req.Header.Set("User-Agent", "AirControl Agent v1.0")
	req.Header.Set("Accept", "*/*")
	resp, err := c.http.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("post inform: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			log.Printf("close inform response: %v", err)
		}
	}()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPayloadSize+headerSize+1))
	if err != nil {
		return Response{}, fmt.Errorf("read inform response: %w", err)
	}
	if len(body) > maxPayloadSize+headerSize {
		return Response{}, errors.New("controller response exceeds maximum size")
	}
	return Response{StatusCode: resp.StatusCode, Status: strconv.Itoa(resp.StatusCode) + " " + http.StatusText(resp.StatusCode), Body: body}, nil
}

func ApplyAdoptionReply(packet []byte, mac string, state *State) (bool, error) {
	if state == nil {
		return false, errors.New("cannot apply adoption reply without state")
	}
	info, payload, err := Decode(packet, state.Key)
	if err != nil {
		return false, fmt.Errorf("decode controller reply: %w", err)
	}
	expectedMAC, err := net.ParseMAC(mac)
	if err != nil {
		return false, fmt.Errorf("parse device MAC: %w", err)
	}
	if !bytes.Equal(expectedMAC, info.MAC[:]) {
		return false, errors.New("controller reply is for a different device MAC")
	}
	var reply struct {
		AuthKey   string `json:"authkey"`
		State     *int   `json:"state"`
		ConfigVer string `json:"cfgversion"`
		MgmtCfg   string `json:"mgmt_cfg"`
	}
	if err := json.Unmarshal(payload, &reply); err != nil {
		return false, fmt.Errorf("parse controller adoption reply: %w", err)
	}
	mgmtCfg := make(map[string]string)
	for _, line := range strings.Split(reply.MgmtCfg, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			mgmtCfg[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	if reply.AuthKey == "" {
		reply.AuthKey = mgmtCfg["authkey"]
	}
	if reply.ConfigVer == "" {
		reply.ConfigVer = mgmtCfg["cfgversion"]
	}
	var nextKey []byte
	if reply.AuthKey != "" {
		key, err := hex.DecodeString(reply.AuthKey)
		if err != nil || len(key) != 16 {
			return false, errors.New("controller reply contains an invalid AES-128 key")
		}
		nextKey = key
	}
	nextAdopted := state.Adopted
	if reply.State != nil {
		if *reply.State != 0 && *reply.State != 2 {
			return false, fmt.Errorf("controller reply contains unsupported adoption state %d", *reply.State)
		}
		nextAdopted = *reply.State == 2
	}
	if nextKey != nil {
		nextAdopted = true
	}
	nextConfigVer := state.ConfigVer
	if reply.ConfigVer != "" {
		nextConfigVer = reply.ConfigVer
	}
	changed := !bytes.Equal(state.Key, nextKey) && nextKey != nil ||
		state.Adopted != nextAdopted || state.ConfigVer != nextConfigVer
	if !changed {
		return false, nil
	}
	if nextKey != nil {
		state.Key = nextKey
	}
	state.Adopted = nextAdopted
	state.ConfigVer = nextConfigVer
	return changed, nil
}
