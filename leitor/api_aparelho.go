package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Sem versão de distribuição, a API pode exigir atualização deste build local.
var readerVersion = "0.0.0"

var (
	errUpdateReader = errors.New("atualize o FlipKin Reader")
	errDevicePaused = errors.New("sincronização pausada")
)

type deviceAPI struct {
	clockStatePath string
	base           *url.URL
	client         *http.Client
}

type pairingRequest struct {
	Code       string    `json:"codigo"`
	WaitSecret string    `json:"segredo_espera"`
	Expires    time.Time `json:"expira_em"`
	ServerTime time.Time `json:"hora_servidor"`
}

type pairingExchange struct {
	Status     string    `json:"situacao"`
	Token      string    `json:"token"`
	BookSecret string    `json:"segredo_chave"`
	Account    string    `json:"conta_ref"`
	RetryAfter int       `json:"retry_em_s"`
	ServerTime time.Time `json:"hora_servidor"`
}

func (e pairingExchange) pairedDevice(id, name string) pairedDevice {
	stamp := ""
	if !e.ServerTime.IsZero() {
		stamp = e.ServerTime.UTC().Format(time.RFC3339)
	}
	return pairedDevice{DeviceID: id, Name: name, Token: e.Token, BookSecret: e.BookSecret, Account: e.Account, PairedAt: stamp}
}

type deviceHTTPError int

func (status deviceHTTPError) Error() string {
	return fmt.Sprintf("API do aparelho respondeu HTTP %d", int(status))
}

var (
	deviceCode     = regexp.MustCompile(`^[ACDEFGHJKMNPQRTUWXY23456789]{8}$`)
	deviceAccount  = regexp.MustCompile(`^c_[0-9a-f]{16}$`)
	deviceSecret   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	errDeviceToken = errors.New("token do aparelho inválido")
)

type deviceQuota struct {
	Restart string `json:"reinicia_em"`
	Warning string `json:"aviso"`
}

type deviceQuotaError struct {
	Delay time.Duration
}

func (*deviceQuotaError) Error() string { return "cota diária do aparelho atingida" }

func quotaDelay(seconds int, quota deviceQuota, serverTime time.Time) time.Duration {
	const maxDelay = 25 * time.Hour
	if seconds > 0 && seconds <= int(maxDelay/time.Second) {
		return time.Duration(seconds) * time.Second
	}
	restart, err := time.Parse(time.RFC3339, quota.Restart)
	if err == nil && !serverTime.IsZero() {
		if delay := restart.Sub(serverTime); delay > 0 && delay <= maxDelay {
			return delay
		}
	}
	return 0
}

func newDeviceAPI(address string) (*deviceAPI, error) {
	base, err := url.Parse(address)
	if err != nil || base.Scheme != "https" || base.Hostname() == "" ||
		base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return nil, errors.New("endereço HTTPS da API do aparelho inválido")
	}
	return &deviceAPI{
		base: base,
		client: &http.Client{
			Timeout:       10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (api *deviceAPI) post(ctx context.Context, route, token string, body, result any) error {
	return api.request(ctx, http.MethodPost, route, token, body, result)
}

func (api *deviceAPI) request(ctx context.Context, method, route, token string, body, result any) error {
	return api.requestWithHeaders(ctx, method, route, token, body, nil, result)
}

func (api *deviceAPI) requestWithHeaders(ctx context.Context, method, route, token string, body any, requestHeaders http.Header, result any) error {
	const maxResponse = 1 << 20
	status, headers, raw, err := api.readResponse(ctx, method, route, token, body, requestHeaders, maxResponse)
	if err != nil {
		return err
	}
	var envelope struct {
		Error      string      `json:"erro"`
		ServerTime time.Time   `json:"hora_servidor"`
		RetryAfter int         `json:"retry_em_s"`
		Quota      deviceQuota `json:"cota"`
	}
	if route == "lote" && status == http.StatusTooManyRequests && json.Unmarshal(raw, &envelope) == nil && envelope.Error == "cota_diaria" {
		delay := quotaDelay(envelope.RetryAfter, envelope.Quota, envelope.ServerTime)
		if delay == 0 {
			seconds, _ := strconv.Atoi(headers.Get("Retry-After"))
			delay = quotaDelay(seconds, deviceQuota{}, time.Time{})
		}
		return &deviceQuotaError{Delay: delay}
	}
	if status != http.StatusOK {
		return deviceHTTPError(status)
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Error != "" || envelope.ServerTime.IsZero() || json.Unmarshal(raw, result) != nil {
		return errors.New("resposta da API do aparelho inválida")
	}
	return nil
}

func (api *deviceAPI) readResponse(ctx context.Context, method, route, token string, body any, headers http.Header, limit int) (int, http.Header, []byte, error) {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, errors.New("pedido da API inválido")
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, api.base.JoinPath(route).String(), payload)
	if err != nil {
		return 0, nil, nil, errors.New("pedido da API inválido")
	}
	for name, values := range headers {
		req.Header[name] = values
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-FK-Plugin", readerVersion)
	req.Header.Set("X-FK-Cliente", "wing")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := api.client.Do(req)
	if err != nil {
		return 0, nil, nil, errors.New("falha de comunicação com a API do aparelho")
	}
	defer response.Body.Close()
	received := time.Now()

	raw, err := io.ReadAll(io.LimitReader(response.Body, int64(limit)+1))
	if err == nil && len(raw) <= limit && route != "pet/png" && api.clockStatePath != "" {
		var sample struct {
			Server time.Time `json:"hora_servidor"`
		}
		if json.Unmarshal(raw, &sample) == nil && !sample.Server.IsZero() {
			saveClockSample(api.clockStatePath, sample.Server, received, currentBootID())
		}
	}
	if response.StatusCode == http.StatusUpgradeRequired {
		return 0, nil, nil, errUpdateReader
	}
	if err != nil || len(raw) > limit {
		return 0, nil, nil, errors.New("resposta da API do aparelho indisponível")
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		var envelope struct {
			Error string `json:"erro"`
		}
		if json.Unmarshal(raw, &envelope) == nil {
			switch {
			case response.StatusCode == http.StatusUnauthorized && envelope.Error == "token_invalido":
				return 0, nil, nil, errDeviceToken
				// Verificar e desparear continuam disponíveis mesmo durante a
			// pausa. Um 403 nessas rotas é uma recusa, nunca uma confirmação.
			case response.StatusCode == http.StatusForbidden &&
				route != "aparelho/verificar" && route != "aparelho/desparear" &&
				(envelope.Error == "pausado_pelo_plano" || envelope.Error == "conta_pausada"):
				return 0, nil, nil, errDevicePaused
			}
		}
	}
	return response.StatusCode, response.Header, raw, nil
}

func (api *deviceAPI) startPairing(ctx context.Context, id, name string) (pairingRequest, error) {
	var result pairingRequest
	err := api.post(ctx, "pareamento/iniciar", "", map[string]string{
		"aparelho_id": id, "nome_aparelho": name,
	}, &result)
	if err != nil {
		return pairingRequest{}, err
	}
	if !deviceCode.MatchString(result.Code) || !deviceSecret.MatchString(result.WaitSecret) ||
		result.ServerTime.IsZero() || !result.Expires.After(result.ServerTime) {
		return pairingRequest{}, errors.New("resposta de início do pareamento inválida")
	}
	return result, nil
}

func (api *deviceAPI) exchangePairing(ctx context.Context, id, waitSecret string) (pairingExchange, error) {
	var result pairingExchange
	err := api.post(ctx, "pareamento/trocar", "", map[string]string{
		"aparelho_id": id, "segredo_espera": waitSecret,
	}, &result)
	if err != nil {
		return pairingExchange{}, err
	}
	switch result.Status {
	case "aguardando", "expirado", "usado", "bloqueado":
		return pairingExchange{Status: result.Status, RetryAfter: result.RetryAfter}, nil
	case "pareado":
		if strings.HasPrefix(result.Token, "fkd_") && len(result.Token) > 4 &&
			deviceSecret.MatchString(result.BookSecret) && deviceAccount.MatchString(result.Account) {
			return result, nil
		}
	}
	return pairingExchange{}, errors.New("resposta de troca do pareamento inválida")
}

func integrationBookKey(partialMD5, bookSecret string) (string, error) {
	fingerprint := strings.TrimPrefix(partialMD5, "md5p:")
	if _, err := hex.DecodeString(fingerprint); len(fingerprint) != 32 || err != nil || !deviceSecret.MatchString(bookSecret) {
		return "", errors.New("dados inválidos para calcular a chave do EPUB")
	}
	secret, _ := hex.DecodeString(bookSecret)
	digest := hmac.New(sha256.New, secret)
	digest.Write([]byte(strings.ToLower(fingerprint)))
	return "k1:" + hex.EncodeToString(digest.Sum(nil)[:16]), nil
}
