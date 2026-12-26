package license

import (
	"context"
	"encoding/json"
)

type checkBody struct {
	Key     string `json:"key"`
	Cluster string `json:"cluster"`
	Nonce   string `json:"nonce"`
}

// Check asks whether key may run on the cluster. It changes nothing on
// the server: no license is bound, moved or released by it.
func (c *Client) Check(
	ctx context.Context, key, clusterUUID string,
) (Result, error) {
	nonce, err := newNonce()
	if err != nil {
		return Result{}, err
	}
	body, err := json.Marshal(checkBody{
		Key: key, Cluster: clusterUUID, Nonce: nonce,
	})
	if err != nil {
		return Result{}, err
	}
	return c.call(ctx, "/license/check", body, callOptions{nonce: nonce})
}
