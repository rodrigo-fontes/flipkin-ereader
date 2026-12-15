package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type testSync struct {
	queue   progressCapture
	batches string
	client  *http.Client
}

type syncResult struct {
	confirmed, pending, rejected int
}

func newTestSync(address string, queue progressCapture) (*testSync, error) {
	base, err := url.Parse(address)
	if err != nil || base.Scheme != "http" || base.User != nil || base.Port() == "" ||
		!net.ParseIP(base.Hostname()).IsLoopback() || base.RawQuery != "" || base.Fragment != "" {
		return nil, fmt.Errorf("use um servidor de teste HTTP em endereço de loopback com porta")
	}
	return &testSync{
		queue:   queue,
		batches: base.JoinPath("functions", "v1", "aparelho", "v1", "lote").String(),
		client: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				DisableKeepAlives: true,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (sync *testSync) send(ctx context.Context) (syncResult, error) {
	var result syncResult
	batch, err := nextOfflineBatch(sync.queue.filename, sync.queue.account)
	if err != nil || len(batch.Records) == 0 {
		return result, err
	}
	if !strings.HasPrefix(batch.ID, sync.queue.device+"-b-") {
		return result, fmt.Errorf("a fila offline pertence a outro aparelho")
	}
	payload, err := json.Marshal(batch)
	if err != nil {
		return result, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, sync.batches, bytes.NewReader(payload))
	if err != nil {
		return result, err
	}
	request.Header.Set("Content-Type", "application/json")
	// Contrato api_aparelho.md 1: o aparelho vem do token; sem X-FK-Aparelho.
	// O token abaixo é só de teste (o servidor de teste não o valida).
	request.Header.Set("Authorization", "Bearer fkd_TESTE")
	request.Header.Set("X-FK-Plugin", "wing-teste")
	response, err := sync.client.Do(request)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	contentType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if response.StatusCode != http.StatusOK || err != nil || contentType != "application/json" {
		return result, fmt.Errorf("resposta HTTP inválida do servidor de teste (status %d)", response.StatusCode)
	}
	const responseLimit = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(response.Body, responseLimit+1))
	if err != nil {
		return result, err
	}
	if len(data) > responseLimit {
		return result, fmt.Errorf("resposta do servidor de teste excede o limite")
	}
	review, err := parseBatchReview(batch, data)
	if err != nil {
		return result, err
	}
	if !review.OK {
		return result, fmt.Errorf("o servidor de teste recusou o lote")
	}
	if err := updateOfflineQueue(sync.queue.filename, sync.queue.account, batch, &review); err != nil {
		return result, err
	}
	for _, item := range review.Records {
		switch item.Action {
		case "confirmar":
			result.confirmed++
		case "descartar_rejeitado":
			result.rejected++
		default:
			result.pending++
		}
	}
	return result, nil
}
