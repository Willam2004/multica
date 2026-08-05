package dingtalk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	defaultOpenAPIHost = "https://api.dingtalk.com"
	connectionPath     = "/v1.0/gateway/connections/open"
	botMessageTopic    = "/v1.0/im/bot/messages/get"
)

type subscription struct {
	Type  string `json:"type"`
	Topic string `json:"topic"`
}

type endpointRequest struct {
	ClientID      string            `json:"clientId"`
	ClientSecret  string            `json:"clientSecret"`
	Subscriptions []subscription    `json:"subscriptions"`
	UserAgent     string            `json:"ua"`
	Extras        map[string]string `json:"extras"`
}

type endpointResponse struct {
	Endpoint string `json:"endpoint"`
	Ticket   string `json:"ticket"`
}

type streamFrame struct {
	Type    string            `json:"type"`
	Headers map[string]string `json:"headers"`
	Data    string            `json:"data"`
}

type streamResponse struct {
	Code    int               `json:"code"`
	Headers map[string]string `json:"headers"`
	Message string            `json:"message"`
	Data    string            `json:"data"`
}

type streamClient struct {
	clientID     string
	clientSecret string
	openAPIHost  string
	httpClient   *http.Client
	dialer       *websocket.Dialer
	writeMu      sync.Mutex
}

func newStreamClient(clientID, clientSecret string) *streamClient {
	return &streamClient{
		clientID:     clientID,
		clientSecret: clientSecret,
		openAPIHost:  defaultOpenAPIHost,
		httpClient:   &http.Client{Timeout: 10 * time.Second},
		dialer:       websocket.DefaultDialer,
	}
}

func (c *streamClient) endpoint(ctx context.Context) (endpointResponse, error) {
	body, err := json.Marshal(endpointRequest{
		ClientID:     c.clientID,
		ClientSecret: c.clientSecret,
		UserAgent:    "multica-dingtalk-stream/1",
		Subscriptions: []subscription{
			{Type: "SYSTEM", Topic: "disconnect"},
			{Type: "SYSTEM", Topic: "ping"},
			{Type: "CALLBACK", Topic: botMessageTopic},
		},
		Extras: map[string]string{},
	})
	if err != nil {
		return endpointResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.openAPIHost+connectionPath, bytes.NewReader(body))
	if err != nil {
		return endpointResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return endpointResponse{}, err
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return endpointResponse{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return endpointResponse{}, fmt.Errorf("dingtalk: open Stream endpoint returned %s: %s", resp.Status, string(responseBody))
	}
	var endpoint endpointResponse
	if err := json.Unmarshal(responseBody, &endpoint); err != nil {
		return endpointResponse{}, fmt.Errorf("dingtalk: decode Stream endpoint: %w", err)
	}
	if endpoint.Endpoint == "" || endpoint.Ticket == "" {
		return endpointResponse{}, errors.New("dingtalk: Stream endpoint response is incomplete")
	}
	return endpoint, nil
}

type frameHandler func(context.Context, botCallback) error

func (c *streamClient) run(ctx context.Context, handler frameHandler) error {
	endpoint, err := c.endpoint(ctx)
	if err != nil {
		return err
	}
	wsURL := endpoint.Endpoint + "?ticket=" + url.QueryEscape(endpoint.Ticket)
	conn, resp, err := c.dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		if resp != nil {
			defer resp.Body.Close()
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			return fmt.Errorf("dingtalk: Stream websocket dial returned %s: %s", resp.Status, string(body))
		}
		return fmt.Errorf("dingtalk: Stream websocket dial: %w", err)
	}
	defer conn.Close()

	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-stop:
		}
	}()
	defer close(stop)

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("dingtalk: Stream read: %w", err)
		}
		var frame streamFrame
		if err := json.Unmarshal(raw, &frame); err != nil {
			continue
		}
		messageID := frame.Headers["messageId"]
		response := streamResponse{Code: http.StatusOK, Headers: map[string]string{
			"messageId":   messageID,
			"contentType": "application/json",
		}}
		switch {
		case frame.Type == "SYSTEM" && frame.Headers["topic"] == "ping":
			response.Data = frame.Data
		case frame.Type == "SYSTEM" && frame.Headers["topic"] == "disconnect":
			_ = c.write(conn, response)
			return errors.New("dingtalk: Stream server requested disconnect")
		case frame.Type == "CALLBACK" && frame.Headers["topic"] == botMessageTopic:
			var callback botCallback
			if err := json.Unmarshal([]byte(frame.Data), &callback); err != nil {
				response.Code = http.StatusBadRequest
				response.Message = "invalid callback payload"
			} else if err := handler(ctx, callback); err != nil {
				response.Code = http.StatusInternalServerError
				response.Message = "inbound processing failed"
				_ = c.write(conn, response)
				return err
			}
		default:
			response.Code = http.StatusNotFound
			response.Message = "handler not found"
		}
		if err := c.write(conn, response); err != nil {
			return fmt.Errorf("dingtalk: Stream ack: %w", err)
		}
	}
}

func (c *streamClient) write(conn *websocket.Conn, response streamResponse) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return conn.WriteJSON(response)
}
