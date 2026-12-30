package torrserver

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"
)

// HasSource checks the running torrent before spending extra time on a slow read.
func (c *Client) HasSource(parent context.Context, id string) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	var stats struct {
		Hash    string `json:"hash"`
		Seeders int    `json:"connected_seeders"`
		Data    int64  `json:"bytes_read_data"`
	}
	body, err := json.Marshal(map[string]string{"action": "get", "hash": id})
	if err != nil {
		return false, err
	}
	if err = c.post(ctx, "/torrents", "application/json", bytes.NewReader(body), &stats); err != nil {
		return false, err
	}
	return strings.EqualFold(stats.Hash, id) && (stats.Seeders > 0 || stats.Data > 0), nil
}
