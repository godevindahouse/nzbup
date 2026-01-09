package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

type StatusName string

const (
	StatusActive   StatusName = "active"
	StatusWaiting  StatusName = "waiting"
	StatusPaused   StatusName = "paused"
	StatusError    StatusName = "error"
	StatusComplete StatusName = "complete"
	StatusRemoved  StatusName = "removed"
)

const (
	MethodAddUri              = "aria2.addUri"
	MethodTellStatus          = "aria2.tellStatus"
	MethodTellActive          = "aria2.tellActive"
	MethodTellWaiting         = "aria2.tellWaiting"
	MethodTellStopped         = "aria2.tellStopped"
	MethodPause               = "aria2.pause"
	MethodForcePause          = "aria2.forcePause"
	MethodUnpause             = "aria2.unpause"
	MethodRemove              = "aria2.remove"
	MethodForceRemove         = "aria2.forceRemove"
	MethodGetGlobalStat       = "aria2.getGlobalStat"
	MethodPurgeDownloadResult = "aria2.purgeDownloadResult"

	// WebSocket notification methods
	MethodOnDownloadComplete   = "aria2.onDownloadComplete"
	MethodOnDownloadStart      = "aria2.onDownloadStart"
	MethodOnDownloadPause      = "aria2.onDownloadPause"
	MethodOnDownloadStop       = "aria2.onDownloadStop"
	MethodOnDownloadError      = "aria2.onDownloadError"
	MethodOnBtDownloadComplete = "aria2.onBtDownloadComplete"
)

type Aria2c interface {
	Add(id, dlURL string) (*AriaResponse, error)
	GetStatusByID(id, gid string) (*Status, error)
	Remove(id, gid string, force bool) (*AriaResponse, error)
}

type aria2c struct {
	ApiKey  string
	BaseURL string
}

func NewAria2c(baseURL, apiKey string) Aria2c {
	return &aria2c{
		BaseURL: baseURL,
		ApiKey:  apiKey,
	}
}

// Add links to the queue
func (a *aria2c) Add(id, dlURL string) (*AriaResponse, error) {
	client := &http.Client{}

	r := AriaRequest{
		Method: MethodAddUri,
		ID:     id,
		Params: []any{
			fmt.Sprintf("token:%s", a.ApiKey),
			[]string{dlURL},
		},
	}

	jsonData, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("could not marshall json: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, a.BaseURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var arr AriaError
		if err := json.NewDecoder(resp.Body).Decode(&arr); err != nil {
			return nil, fmt.Errorf("could not decode json: %v", err)
		}
		return nil, fmt.Errorf("Err: %s and code: %d", arr.Error.Message, arr.Error.Code)
	}
	var add AriaResponse
	if err := json.NewDecoder(resp.Body).Decode(&add); err != nil {
		return nil, fmt.Errorf("could not decode json: %v", err)
	}

	return &add, nil
}

func (a *aria2c) GetStatusByID(id, gid string) (*Status, error) {
	client := &http.Client{}

	r := AriaRequest{
		Method: MethodTellStatus,
		ID:     id,
		Params: []any{
			fmt.Sprintf("token:%s", a.ApiKey),
			gid,
			[]string{
				"gid",
				"status",
				"totalLength",
				"completedLength",
				"downloadSpeed",
				"files",
			},
		},
	}

	jsonData, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("could not marshall json: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, a.BaseURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var arr AriaError
		if err := json.NewDecoder(resp.Body).Decode(&arr); err != nil {
			return nil, fmt.Errorf("could not decode json: %v", err)
		}
		return nil, fmt.Errorf("Err: %s and code: %d", arr.Error.Message, arr.Error.Code)
	}

	var s Status
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		return nil, fmt.Errorf("could not decode json: %v", err)
	}

	return &s, nil
}

func (a *aria2c) Remove(id, gid string, force bool) (*AriaResponse, error) {
	client := &http.Client{}

	method := MethodRemove
	if force {
		method = MethodForceRemove
	}

	r := AriaRequest{
		Method: method,
		ID:     id,
		Params: []any{
			fmt.Sprintf("token:%s", a.ApiKey),
			gid,
		},
	}

	jsonData, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("could not marshall json: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, a.BaseURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var arr AriaError
		if err := json.NewDecoder(resp.Body).Decode(&arr); err != nil {
			return nil, fmt.Errorf("could not decode json: %v", err)
		}
		return nil, fmt.Errorf("Err: %s and code: %d", arr.Error.Message, arr.Error.Code)
	}

	var s AriaResponse
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		return nil, fmt.Errorf("could not decode json: %v", err)
	}

	return &s, nil
}

type AriaRequest struct {
	Method string `json:"method"`
	ID     string `json:"id"`
	Params []any  `json:"params"`
}

type AriaResponse struct {
	ID      string `json:"id"`
	Jsonrpc string `json:"jsonrpc"`
	Result  string `json:"result"`
}

type Status struct {
	ID      string `json:"id"`
	Jsonrpc string `json:"jsonrpc"`
	Result  struct {
		CompletedLength string `json:"completedLength"`
		DownloadSpeed   string `json:"downloadSpeed"`
		Files           []File `json:"files"`
		Gid             string `json:"gid"`
		Status          string `json:"status"`
		TotalLength     string `json:"totalLength"`
	} `json:"result"`
}

type AriaError struct {
	ID      string `json:"id"`
	Jsonrpc string `json:"jsonrpc"`
	Error   struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type URI struct {
	Status string `json:"status"`
	URI    string `json:"uri"`
}

type File struct {
	CompletedLength string `json:"completedLength"`
	Index           string `json:"index"`
	Length          string `json:"length"`
	Path            string `json:"path"`
	Selected        string `json:"selected"`
	Uris            []URI  `json:"uris"`
}
