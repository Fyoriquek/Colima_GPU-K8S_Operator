package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	baseURL		string
	httpClient	*http.Client
}

func NewClient(baseURL string) *Client{
	return &Client{
		baseURL:	baseURL,
		httpClient:	&http.Client{Timeout: 15 * time.Minute},
	}
}

func (c *Client) PullModel(ctx context.Context, modelName string) error{
	body, err := json.Marshal(map[string]any{
		"model": modelName,
		"stream": false,	
	})
	if err != nil{
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/pull", bytes.NewReader(body))
	if err != nil {
		return nil
	}

	req.Header.Set("Content-Type", "application/json")
	
	resp, err := c.httpClient.Do(req)
	if err != nil{
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK{
		respBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("ollama returned %d: %s", resp.StatusCode, string(respBytes))
	}

	return nil

}

func (c *Client) ModelExists(ctx context.Context, modelName string) (bool, error){
	body, err := json.Marshal(map[string]any{
		"model" : modelName,
	})
	if err != nil{
		return false, err
	}
	
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/show", bytes.NewReader(body))
	if err != nil{
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, err
	}

	defer resp.Body.Close()

	switch resp.StatusCode{
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		respBytes, _ := io.ReadAll(resp.Body)
		return false, fmt.Errorf("ollama /api/show returned %d: %s", resp.StatusCode, string(respBytes))
	}
}



func (c *Client) DeleteModel(ctx context.Context, modelName string) error{
	body, err := json.Marshal(map[string]any{
		"model": modelName,
	})
	if err != nil{
		return err
	}
	
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+"/api/delete", bytes.NewReader(body))
	if err != nil{
		return err
	}
	
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil{
		return err
	}
	
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound{
		respBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("ollama delete returned %d: %s", resp.StatusCode, string(respBytes))
	}
	return nil
}


