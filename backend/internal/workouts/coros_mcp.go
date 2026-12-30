package workouts

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const DefaultCorosMCPURL = "https://mcp.coros.com/mcp"

// CorosMCPClient handles RFC 9728/8414/7591 OAuth 2.1 + PKCE and Streamable HTTP MCP calls to COROS.
type CorosMCPClient struct {
	mcpURL     string
	httpClient *http.Client
}

// NewCorosMCPClient creates a CorosMCPClient pointing at mcpURL (or DefaultCorosMCPURL when empty).
func NewCorosMCPClient(mcpURL string) *CorosMCPClient {
	target := strings.TrimSpace(mcpURL)
	if target == "" {
		target = DefaultCorosMCPURL
	}
	return &CorosMCPClient{
		mcpURL:     target,
		httpClient: &http.Client{Timeout: 45 * time.Second},
	}
}

// CorosOAuthMetadata holds discovered OAuth 2.1 endpoints for the COROS MCP server.
type CorosOAuthMetadata struct {
	Resource              string   `json:"resource"`
	AuthorizationServers  []string `json:"authorization_servers"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint"`
	ScopesSupported       []string `json:"scopes_supported"`
}

type corosDCRResponse struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

type corosTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func randomBase64URL(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (c *CorosMCPClient) getJSON(ctx context.Context, targetURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d de %s: %s", resp.StatusCode, targetURL, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("JSON invàlid de %s: %w", targetURL, err)
	}
	return nil
}

// DiscoverOAuth discovers the protected resource and authorization server metadata for mcpBaseURL.
func (c *CorosMCPClient) DiscoverOAuth(ctx context.Context, mcpBaseURL string) (*CorosOAuthMetadata, error) {
	u, err := url.Parse(strings.TrimSpace(mcpBaseURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("URL MCP de COROS no vàlida: %q", mcpBaseURL)
	}
	origin := u.Scheme + "://" + u.Host

	var prm struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
		ScopesSupported      []string `json:"scopes_supported"`
	}
	if err := c.getJSON(ctx, origin+"/.well-known/oauth-protected-resource", &prm); err != nil {
		return nil, fmt.Errorf("error descobrint oauth-protected-resource de COROS: %w", err)
	}
	if len(prm.AuthorizationServers) == 0 {
		return nil, fmt.Errorf("COROS no ha retornat cap authorization_server")
	}
	authOrigin := strings.TrimRight(prm.AuthorizationServers[0], "/")

	var asm struct {
		AuthorizationEndpoint string   `json:"authorization_endpoint"`
		TokenEndpoint         string   `json:"token_endpoint"`
		RegistrationEndpoint  string   `json:"registration_endpoint"`
		ScopesSupported       []string `json:"scopes_supported"`
	}
	if err := c.getJSON(ctx, authOrigin+"/.well-known/oauth-authorization-server", &asm); err != nil {
		return nil, fmt.Errorf("error descobrint oauth-authorization-server de COROS: %w", err)
	}
	if asm.AuthorizationEndpoint == "" || asm.TokenEndpoint == "" {
		return nil, fmt.Errorf("metadades OAuth de COROS incompletes")
	}
	scopes := asm.ScopesSupported
	if len(scopes) == 0 {
		scopes = prm.ScopesSupported
	}
	if len(scopes) == 0 {
		scopes = []string{"openid", "mcp.tools", "offline_access"}
	}
	resource := prm.Resource
	if resource == "" {
		resource = origin
	}

	return &CorosOAuthMetadata{
		Resource:              resource,
		AuthorizationServers:  prm.AuthorizationServers,
		AuthorizationEndpoint: asm.AuthorizationEndpoint,
		TokenEndpoint:         asm.TokenEndpoint,
		RegistrationEndpoint:  asm.RegistrationEndpoint,
		ScopesSupported:       scopes,
	}, nil
}

// RegisterDynamicClient registers an OAuth public client with PKCE at regEndpoint (RFC 7591).
func (c *CorosMCPClient) RegisterDynamicClient(ctx context.Context, regEndpoint, redirectURI string) (clientID, clientSecret string, err error) {
	if strings.TrimSpace(regEndpoint) == "" {
		return "", "", fmt.Errorf("COROS no exposa endpoint de registre dinàmic OAuth")
	}
	payload := map[string]any{
		"client_name":                "Recomp",
		"redirect_uris":              []string{redirectURI},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, regEndpoint, bytes.NewReader(b))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("error registrant client OAuth a COROS: %w", err)
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("error DCR COROS (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed corosDCRResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil || parsed.ClientID == "" {
		return "", "", fmt.Errorf("resposta DCR de COROS invàlida")
	}
	return parsed.ClientID, parsed.ClientSecret, nil
}

func (c *CorosMCPClient) postTokenForm(ctx context.Context, tokenEndpoint string, form url.Values) (*corosTokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error intercanviant token OAuth de COROS: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var parsed corosTokenResponse
	_ = json.Unmarshal(body, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := parsed.ErrorDesc
		if msg == "" {
			msg = parsed.Error
		}
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return nil, fmt.Errorf("COROS OAuth error (HTTP %d): %s", resp.StatusCode, msg)
	}
	if parsed.AccessToken == "" {
		return nil, fmt.Errorf("COROS no ha retornat access_token")
	}
	return &parsed, nil
}

// StartCorosOAuth runs discovery + dynamic client registration + PKCE generation and persists OAuth state.
func (s *Service) StartCorosOAuth(ctx context.Context, userID, redirectURI string) (string, error) {
	meta, err := s.corosClient.DiscoverOAuth(ctx, s.corosClient.mcpURL)
	if err != nil {
		return "", err
	}
	clientID, clientSecret, err := s.corosClient.RegisterDynamicClient(ctx, meta.RegistrationEndpoint, redirectURI)
	if err != nil {
		return "", err
	}
	state, err := randomBase64URL(32)
	if err != nil {
		return "", err
	}
	verifier, err := randomBase64URL(32)
	if err != nil {
		return "", err
	}

	var clientSecretEnc string
	if clientSecret != "" {
		enc, err := s.cipher.Encrypt(clientSecret)
		if err != nil {
			return "", err
		}
		clientSecretEnc = enc
	}

	err = s.repo.SaveOAuthState(ctx, OAuthState{
		State:           state,
		UserID:          userID,
		Provider:        "coros",
		CodeVerifier:    verifier,
		RedirectURI:     redirectURI,
		ClientID:        clientID,
		ClientSecretEnc: clientSecretEnc,
		TokenEndpoint:   meta.TokenEndpoint,
		MCPURL:          s.corosClient.mcpURL,
		ExpiresAt:       time.Now().Add(15 * time.Minute),
	})
	if err != nil {
		return "", err
	}

	authURL, err := url.Parse(meta.AuthorizationEndpoint)
	if err != nil {
		return "", err
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", strings.Join(meta.ScopesSupported, " "))
	q.Set("state", state)
	q.Set("code_challenge", pkceChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	if meta.Resource != "" {
		q.Set("resource", meta.Resource)
	}
	authURL.RawQuery = q.Encode()
	return authURL.String(), nil
}

// CompleteCorosOAuth exchanges the authorization code and stores encrypted COROS OAuth tokens.
func (s *Service) CompleteCorosOAuth(ctx context.Context, code, state string) (string, error) {
	st, err := s.repo.ConsumeOAuthState(ctx, strings.TrimSpace(state))
	if err != nil {
		return "", err
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", strings.TrimSpace(code))
	form.Set("redirect_uri", st.RedirectURI)
	form.Set("client_id", st.ClientID)
	form.Set("code_verifier", st.CodeVerifier)
	if st.ClientSecretEnc != "" {
		sec, err := s.cipher.Decrypt(st.ClientSecretEnc)
		if err != nil {
			return "", fmt.Errorf("error desxifrant client_secret de COROS: %w", err)
		}
		form.Set("client_secret", sec)
	}

	tok, err := s.corosClient.postTokenForm(ctx, st.TokenEndpoint, form)
	if err != nil {
		return "", err
	}

	accessEnc, err := s.cipher.Encrypt(tok.AccessToken)
	if err != nil {
		return "", err
	}
	var refreshEnc string
	if tok.RefreshToken != "" {
		refreshEnc, err = s.cipher.Encrypt(tok.RefreshToken)
		if err != nil {
			return "", err
		}
	}
	var expPtr *time.Time
	if tok.ExpiresIn > 0 {
		exp := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
		expPtr = &exp
	}

	mcpURL := st.MCPURL
	if mcpURL == "" {
		mcpURL = s.corosClient.mcpURL
	}
	if err := s.repo.SaveCorosTokens(
		ctx, st.UserID, mcpURL, st.TokenEndpoint, st.ClientID, st.ClientSecretEnc, accessEnc, refreshEnc, expPtr,
	); err != nil {
		return "", err
	}
	return st.UserID, nil
}

// DisconnectCoros removes stored COROS OAuth tokens for a user.
func (s *Service) DisconnectCoros(ctx context.Context, userID string) error {
	return s.repo.ClearCorosIntegration(ctx, userID)
}

func (s *Service) ensureFreshCorosToken(ctx context.Context, secrets *UserIntegrationSecrets) (accessToken, mcpURL string, err error) {
	if secrets.CorosAccessTokenEnc == "" {
		return "", "", fmt.Errorf("COROS no està connectat")
	}
	access, err := s.cipher.Decrypt(secrets.CorosAccessTokenEnc)
	if err != nil {
		return "", "", fmt.Errorf("error desxifrant token de COROS: %w", err)
	}
	mcpURL = secrets.CorosServerURL
	if mcpURL == "" {
		mcpURL = s.corosClient.mcpURL
	}

	needsRefresh := secrets.CorosTokenExpiresAt != nil && time.Now().Add(10*time.Minute).After(*secrets.CorosTokenExpiresAt)
	if !needsRefresh || secrets.CorosRefreshTokenEnc == "" || secrets.CorosTokenEndpoint == "" || secrets.CorosClientID == "" {
		if secrets.CorosTokenExpiresAt != nil && time.Now().After(*secrets.CorosTokenExpiresAt) && secrets.CorosRefreshTokenEnc == "" {
			return "", "", fmt.Errorf("la sessió de COROS ha caducat; torna a connectar-la a Ajustos")
		}
		return access, mcpURL, nil
	}

	refreshTok, err := s.cipher.Decrypt(secrets.CorosRefreshTokenEnc)
	if err != nil {
		return "", "", fmt.Errorf("error desxifrant refresh token COROS: %w", err)
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshTok)
	form.Set("client_id", secrets.CorosClientID)
	if secrets.CorosClientSecretEnc != "" {
		sec, decErr := s.cipher.Decrypt(secrets.CorosClientSecretEnc)
		if decErr == nil && sec != "" {
			form.Set("client_secret", sec)
		}
	}

	tok, refErr := s.corosClient.postTokenForm(ctx, secrets.CorosTokenEndpoint, form)
	if refErr != nil {
		if secrets.CorosTokenExpiresAt != nil && time.Now().After(*secrets.CorosTokenExpiresAt) {
			return "", "", fmt.Errorf("error renovant sessió de COROS: %w", refErr)
		}
		log.Printf("COROS token refresh warning per usuari %s: %v", secrets.UserID, refErr)
		return access, mcpURL, nil
	}

	accessEnc, err := s.cipher.Encrypt(tok.AccessToken)
	if err != nil {
		return "", "", err
	}
	var newRefreshEnc string
	if tok.RefreshToken != "" {
		newRefreshEnc, err = s.cipher.Encrypt(tok.RefreshToken)
		if err != nil {
			return "", "", err
		}
	}
	var expPtr *time.Time
	if tok.ExpiresIn > 0 {
		exp := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
		expPtr = &exp
	}
	if saveErr := s.repo.SaveCorosTokens(
		ctx, secrets.UserID, mcpURL, secrets.CorosTokenEndpoint, secrets.CorosClientID, secrets.CorosClientSecretEnc, accessEnc, newRefreshEnc, expPtr,
	); saveErr != nil {
		log.Printf("COROS SaveCorosTokens warning per usuari %s: %v", secrets.UserID, saveErr)
	}
	return tok.AccessToken, mcpURL, nil
}

// --- Streamable HTTP MCP Transport ---

type mcpRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type mcpRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type mcpToolCallResult struct {
	IsError bool `json:"isError"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

func (c *CorosMCPClient) postMCP(ctx context.Context, mcpURL, accessToken, sessionID string, rpc mcpRPCRequest, expectID int) (json.RawMessage, string, error) {
	b, err := json.Marshal(rpc)
	if err != nil {
		return nil, sessionID, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, mcpURL, bytes.NewReader(b))
	if err != nil {
		return nil, sessionID, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, sessionID, fmt.Errorf("error connectant amb COROS MCP: %w", err)
	}
	defer resp.Body.Close()

	if sid := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); sid != "" {
		sessionID = sid
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, sessionID, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, sessionID, fmt.Errorf("COROS ha rebutjat el token (401); torna a connectar COROS a Ajustos")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, sessionID, fmt.Errorf("COROS MCP HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if expectID == 0 {
		return nil, sessionID, nil
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	var rpcResp *mcpRPCResponse
	if strings.Contains(ct, "text/event-stream") {
		rpcResp, err = extractSSEJSONRPC(body, expectID)
	} else {
		rpcResp, err = extractJSONRPC(body, expectID)
	}
	if err != nil {
		return nil, sessionID, err
	}
	if rpcResp.Error != nil {
		return nil, sessionID, fmt.Errorf("COROS MCP RPC error (%d): %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	return rpcResp.Result, sessionID, nil
}

func rpcIDMatches(raw json.RawMessage, target int) bool {
	if len(raw) == 0 {
		return false
	}
	var idNum int
	if err := json.Unmarshal(raw, &idNum); err == nil {
		return idNum == target
	}
	var idStr string
	if err := json.Unmarshal(raw, &idStr); err == nil {
		return idStr == strconv.Itoa(target)
	}
	return false
}

func extractJSONRPC(body []byte, targetID int) (*mcpRPCResponse, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("resposta buida de COROS MCP")
	}
	if trimmed[0] == '[' {
		var batch []mcpRPCResponse
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			return nil, fmt.Errorf("error parsejant lot JSON-RPC: %w", err)
		}
		for i := range batch {
			if rpcIDMatches(batch[i].ID, targetID) || batch[i].Error != nil || len(batch[i].Result) > 0 {
				return &batch[i], nil
			}
		}
		return nil, fmt.Errorf("no s'ha trobat resposta JSON-RPC #%d", targetID)
	}
	var single mcpRPCResponse
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return nil, fmt.Errorf("error parsejant resposta JSON-RPC de COROS MCP: %w", err)
	}
	return &single, nil
}

func extractSSEJSONRPC(body []byte, targetID int) (*mcpRPCResponse, error) {
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var dataBuf []string
	var fallback *mcpRPCResponse

	flush := func() *mcpRPCResponse {
		if len(dataBuf) == 0 {
			return nil
		}
		joined := strings.TrimSpace(strings.Join(dataBuf, "\n"))
		dataBuf = nil
		if joined == "" || joined == "[DONE]" {
			return nil
		}
		resp, err := extractJSONRPC([]byte(joined), targetID)
		if err != nil {
			return nil
		}
		if rpcIDMatches(resp.ID, targetID) {
			return resp
		}
		if fallback == nil && (len(resp.Result) > 0 || resp.Error != nil) {
			fallback = resp
		}
		return nil
	}

	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			if match := flush(); match != nil {
				return match, nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataBuf = append(dataBuf, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if match := flush(); match != nil {
		return match, nil
	}
	if fallback != nil {
		return fallback, nil
	}
	return nil, fmt.Errorf("resposta SSE de COROS MCP sense resultat JSON-RPC")
}

// MCPSession wraps an initialized Streamable HTTP connection to COROS MCP.
type MCPSession struct {
	client      *CorosMCPClient
	mcpURL      string
	accessToken string
	sessionID   string
	nextID      int
}

// OpenSession sends initialize and notifications/initialized to COROS MCP.
func (c *CorosMCPClient) OpenSession(ctx context.Context, mcpURL, accessToken string) (*MCPSession, error) {
	if mcpURL == "" {
		mcpURL = c.mcpURL
	}
	_, sid, err := c.postMCP(ctx, mcpURL, accessToken, "", mcpRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{},
			"clientInfo": map[string]string{
				"name":    "recomp",
				"version": "1.0.0",
			},
		},
	}, 1)
	if err != nil {
		return nil, err
	}
	// Best-effort initialized notification
	_, _, _ = c.postMCP(ctx, mcpURL, accessToken, sid, mcpRPCRequest{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
	}, 0)

	return &MCPSession{
		client:      c,
		mcpURL:      mcpURL,
		accessToken: accessToken,
		sessionID:   sid,
		nextID:      2,
	}, nil
}

// CallTool invokes one MCP tool and returns its concatenated text content.
func (s *MCPSession) CallTool(ctx context.Context, name string, args map[string]any) (string, error) {
	reqID := s.nextID
	s.nextID++
	resRaw, newSID, err := s.client.postMCP(ctx, s.mcpURL, s.accessToken, s.sessionID, mcpRPCRequest{
		JSONRPC: "2.0",
		ID:      reqID,
		Method:  "tools/call",
		Params: map[string]any{
			"name":      name,
			"arguments": args,
		},
	}, reqID)
	if newSID != "" {
		s.sessionID = newSID
	}
	if err != nil {
		return "", err
	}

	var parsed mcpToolCallResult
	if err := json.Unmarshal(resRaw, &parsed); err != nil {
		return string(resRaw), nil
	}
	var texts []string
	for _, block := range parsed.Content {
		if strings.TrimSpace(block.Text) != "" {
			texts = append(texts, block.Text)
		}
	}
	joined := strings.Join(texts, "\n")
	if parsed.IsError {
		if joined == "" {
			joined = "error executant eina COROS MCP"
		}
		return "", fmt.Errorf("%s: %s", name, joined)
	}
	if joined == "" && len(resRaw) > 0 {
		return string(resRaw), nil
	}
	return joined, nil
}

// --- COROS MCP Output Parsers (JSON + Formatted Text) ---

var (
	reISODate        = regexp.MustCompile(`\b(20\d{2}-\d{2}-\d{2})\b`)
	reCompactDate    = regexp.MustCompile(`\b(20\d{2})(\d{2})(\d{2})\b`)
	reDateTime       = regexp.MustCompile(`\b(20\d{2}-\d{2}-\d{2})[T ](\d{2}:\d{2}(?::\d{2})?(?:Z|[+-]\d{2}:?\d{2})?)\b`)
	reStepsKV        = regexp.MustCompile(`(?i)(?:steps?|total\s*steps?)[^0-9\n]{0,12}(\d{1,7})`)
	reCaloriesKV     = regexp.MustCompile(`(?i)(?:active\s*calories?|calories?(?:\s*burned)?|kcal)[^0-9\n]{0,12}(\d{1,6})`)
	reRestingHRKV    = regexp.MustCompile(`(?i)(?:resting\s*(?:heart\s*rate|hr)|rhr)[^0-9\n]{0,12}(\d{2,3})`)
	reAvgHRKV        = regexp.MustCompile(`(?i)(?:average\s*(?:heart\s*rate|hr)|avg\s*hr)[^0-9\n]{0,12}(\d{2,3})`)
	reSleepHMKV      = regexp.MustCompile(`(?i)(?:daily\s*sleep|main\s*sleep(?:\s*\(asleep\))?|total\s*sleep|sleep\s*duration)[^0-9\n]{0,15}(\d{1,2})\s*h(?:\s*(\d{1,2})\s*(?:m|min))?`)
	reSleepMinKV     = regexp.MustCompile(`(?i)(?:daily\s*sleep|main\s*sleep(?:\s*\(asleep\))?|total\s*sleep|sleep\s*duration)[^0-9\n]{0,15}(\d{2,4})\s*min`)
	reDurationHMS    = regexp.MustCompile(`(?i)(?:duration|workout\s*time|time)\s*:\s*(\d{1,2}):(\d{2})(?::(\d{2}))?`)
	reSportHeader    = regexp.MustCompile(`(?m)^\s*\d+\.\s+(.+?)\s+[—-]\s+(20\d{2}-\d{2}-\d{2})`)
	reLabelIDKV      = regexp.MustCompile(`(?i)labelId["':=\s]+([A-Za-z0-9_-]+)`)
	reSportTypeKV    = regexp.MustCompile(`(?i)sportType["':=\s]+(\d+)`)
	reSportParenCode = regexp.MustCompile(`Sport\((\d+)\)`)
	reStartTSKV      = regexp.MustCompile(`(?i)startTimestamp["':=\s]+(\d{10,13})`)
)

func normalizeCorosDate(s string) string {
	s = strings.TrimSpace(s)
	if m := reISODate.FindStringSubmatch(s); len(m) == 2 {
		return m[1]
	}
	if m := reCompactDate.FindStringSubmatch(s); len(m) == 4 {
		return m[1] + "-" + m[2] + "-" + m[3]
	}
	return ""
}

func jsonNumberInt(v any) (int, bool) {
	switch val := v.(type) {
	case float64:
		return int(val + 0.5), true
	case int:
		return val, true
	case int64:
		return int(val), true
	case string:
		val = strings.TrimSpace(val)
		if val == "" {
			return 0, false
		}
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			return int(f + 0.5), true
		}
	}
	return 0, false
}

func jsonString(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	}
	return ""
}

func mergeDailyEntry(byDate map[string]*GarminDailyPayload, d GarminDailyPayload) {
	if d.ActivityDate == "" {
		return
	}
	cur, ok := byDate[d.ActivityDate]
	if !ok {
		copyD := d
		byDate[d.ActivityDate] = &copyD
		return
	}
	if d.Steps > 0 {
		cur.Steps = d.Steps
	}
	if d.ActiveKcal > 0 {
		cur.ActiveKcal = d.ActiveKcal
	}
	if d.SleepMinutes != nil && *d.SleepMinutes > 0 {
		v := *d.SleepMinutes
		cur.SleepMinutes = &v
	}
	if d.RestingHR != nil && *d.RestingHR > 0 {
		v := *d.RestingHR
		cur.RestingHR = &v
	}
}

func sortedDailySlice(byDate map[string]*GarminDailyPayload) []GarminDailyPayload {
	dates := make([]string, 0, len(byDate))
	for d := range byDate {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	out := make([]GarminDailyPayload, 0, len(dates))
	for _, d := range dates {
		out = append(out, *byDate[d])
	}
	return out
}

// ParseCorosDailyHealth extracts per-day steps, calories, resting HR, and sleep from queryDailyHealthData output.
func ParseCorosDailyHealth(text string) []GarminDailyPayload {
	byDate := map[string]*GarminDailyPayload{}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}

	// 1. JSON path
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var raw any
		if err := json.Unmarshal([]byte(trimmed), &raw); err == nil {
			var walk func(node any, curDate string)
			walk = func(node any, curDate string) {
				switch v := node.(type) {
				case []any:
					for _, item := range v {
						walk(item, curDate)
					}
				case map[string]any:
					dateStr := curDate
					for _, dk := range []string{"date", "activity_date", "happenDay", "day", "wakeUpDate", "wakeup_date"} {
						if ds := normalizeCorosDate(jsonString(v[dk])); ds != "" {
							dateStr = ds
							break
						}
					}
					if dateStr != "" {
						var entry GarminDailyPayload
						entry.ActivityDate = dateStr
						for _, sk := range []string{"steps", "step", "stepCount", "totalSteps"} {
							if n, ok := jsonNumberInt(v[sk]); ok && n > 0 {
								entry.Steps = n
								break
							}
						}
						for _, ck := range []string{"active_kcal", "activeKcal", "calories", "kcal", "calorie"} {
							if n, ok := jsonNumberInt(v[ck]); ok && n > 0 {
								entry.ActiveKcal = n
								break
							}
						}
						for _, rk := range []string{"resting_hr", "restingHr", "restingHeartRate", "rhr"} {
							if n, ok := jsonNumberInt(v[rk]); ok && n >= 25 && n <= 200 {
								entry.RestingHR = &n
								break
							}
						}
						for _, slk := range []string{"sleep_minutes", "sleepMinutes", "totalSleepMinutes", "dailySleepMinutes", "mainSleepMinutes"} {
							if n, ok := jsonNumberInt(v[slk]); ok && n > 0 {
								entry.SleepMinutes = &n
								break
							}
						}
						if entry.Steps > 0 || entry.ActiveKcal > 0 || entry.RestingHR != nil || entry.SleepMinutes != nil {
							mergeDailyEntry(byDate, entry)
						}
					}
					for key, child := range v {
						childDate := dateStr
						if kd := normalizeCorosDate(key); kd != "" {
							childDate = kd
						}
						walk(child, childDate)
					}
				}
			}
			walk(raw, "")
			if len(byDate) > 0 {
				return sortedDailySlice(byDate)
			}
		}
	}

	// 2. Text/Markdown line-by-line parser
	curDate := ""
	for _, line := range strings.Split(trimmed, "\n") {
		if d := normalizeCorosDate(line); d != "" {
			curDate = d
		}
		if curDate == "" {
			continue
		}
		var entry GarminDailyPayload
		entry.ActivityDate = curDate
		if m := reStepsKV.FindStringSubmatch(line); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				entry.Steps = n
			}
		}
		if m := reCaloriesKV.FindStringSubmatch(line); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				entry.ActiveKcal = n
			}
		}
		if m := reRestingHRKV.FindStringSubmatch(line); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n >= 25 && n <= 200 {
				entry.RestingHR = &n
			}
		}
		if mins, ok := parseSleepMinutesFromLine(line); ok {
			entry.SleepMinutes = &mins
		}
		if entry.Steps > 0 || entry.ActiveKcal > 0 || entry.RestingHR != nil || entry.SleepMinutes != nil {
			mergeDailyEntry(byDate, entry)
		}
	}

	return sortedDailySlice(byDate)
}

func parseSleepMinutesFromLine(line string) (int, bool) {
	if m := reSleepHMKV.FindStringSubmatch(line); len(m) >= 2 {
		h, err := strconv.Atoi(m[1])
		if err == nil {
			mins := 0
			if len(m) >= 3 && m[2] != "" {
				mins, _ = strconv.Atoi(m[2])
			}
			total := h*60 + mins
			if total > 0 {
				return total, true
			}
		}
	}
	if m := reSleepMinKV.FindStringSubmatch(line); len(m) == 2 {
		if total, err := strconv.Atoi(m[1]); err == nil && total > 0 {
			return total, true
		}
	}
	return 0, false
}

// ParseCorosSleepOverview extracts per-day sleep minutes from querySleepOverview output.
func ParseCorosSleepOverview(text string) []GarminDailyPayload {
	return ParseCorosDailyHealth(text)
}

// CorosActivityRecord represents one activity parsed from querySportRecords + optional queryActivitySummary.
type CorosActivityRecord struct {
	LabelID         string
	SportType       int
	ActivityType    string
	Title           string
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationMinutes int
	AvgHR           *int
	CaloriesBurned  *int
	RawPayload      json.RawMessage
}

func normalizeCorosSportType(sportType int, name string) (actType, title string) {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.Contains(lower, "strength") || strings.Contains(lower, "weight") || strings.Contains(lower, "gym") || strings.Contains(lower, "muscul") || strings.Contains(lower, "força"):
		actType = "strength_training"
	case strings.Contains(lower, "trail"):
		actType = "trail_running"
	case strings.Contains(lower, "run") || strings.Contains(lower, "treadmill") || strings.Contains(lower, "track"):
		actType = "running"
	case strings.Contains(lower, "cycl") || strings.Contains(lower, "bike") || strings.Contains(lower, "biking") || strings.Contains(lower, "gravel"):
		actType = "cycling"
	case strings.Contains(lower, "swim"):
		actType = "swimming"
	case strings.Contains(lower, "hike") || strings.Contains(lower, "hik"):
		actType = "hiking"
	case strings.Contains(lower, "walk"):
		actType = "walking"
	case strings.Contains(lower, "cardio") || strings.Contains(lower, "rowing") || strings.Contains(lower, "elliptical"):
		actType = "indoor_cardio"
	default:
		switch sportType / 100 {
		case 1:
			actType = "running"
		case 2:
			actType = "cycling"
		case 3:
			actType = "swimming"
		case 6:
			actType = "strength_training"
		default:
			if lower != "" && !strings.HasPrefix(lower, "sport(") {
				actType = strings.ReplaceAll(lower, " ", "_")
			} else {
				actType = "other"
			}
		}
	}

	title = strings.TrimSpace(name)
	if title == "" || strings.HasPrefix(title, "Sport(") {
		switch actType {
		case "strength_training":
			title = "Entrenament de força (COROS)"
		case "running", "trail_running":
			title = "Cursa (COROS)"
		case "cycling":
			title = "Ciclisme (COROS)"
		case "swimming":
			title = "Natació (COROS)"
		case "hiking":
			title = "Senderisme (COROS)"
		case "walking":
			title = "Caminada (COROS)"
		default:
			title = "Activitat COROS"
		}
	}
	return actType, title
}

func parseDurationMinutesFromText(line string) (int, bool) {
	m := reDurationHMS.FindStringSubmatch(line)
	if len(m) < 3 {
		return 0, false
	}
	a, errA := strconv.Atoi(m[1])
	b, errB := strconv.Atoi(m[2])
	if errA != nil || errB != nil {
		return 0, false
	}
	if len(m) >= 4 && m[3] != "" {
		// H:MM:SS
		sec, _ := strconv.Atoi(m[3])
		return a*60 + b + (sec+30)/60, true
	}
	// MM:SS
	return a + (b+30)/60, true
}

// ParseCorosSportRecords extracts workouts from querySportRecords output.
func ParseCorosSportRecords(text string, loc *time.Location) []CorosActivityRecord {
	if loc == nil {
		loc = time.UTC
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}

	// 1. JSON format
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var raw any
		if err := json.Unmarshal([]byte(trimmed), &raw); err == nil {
			var out []CorosActivityRecord
			var walk func(node any)
			walk = func(node any) {
				switch v := node.(type) {
				case []any:
					for _, item := range v {
						walk(item)
					}
				case map[string]any:
					labelID := jsonString(v["labelId"])
					if labelID == "" {
						labelID = jsonString(v["id"])
					}
					sportType, _ := jsonNumberInt(v["sportType"])
					startTS, hasTS := jsonNumberInt(v["startTimestamp"])
					dateStr := jsonString(v["date"])
					if labelID != "" || hasTS || dateStr != "" {
						var startedAt time.Time
						if hasTS && startTS > 0 {
							if startTS > 1e12 {
								startedAt = time.UnixMilli(int64(startTS)).UTC()
							} else {
								startedAt = time.Unix(int64(startTS), 0).UTC()
							}
						} else if tsStr := jsonString(v["startedAt"]); tsStr != "" {
							if t, err := time.Parse(time.RFC3339, tsStr); err == nil {
								startedAt = t
							}
						} else if d := normalizeCorosDate(dateStr); d != "" {
							if t, err := time.ParseInLocation("2006-01-02", d, loc); err == nil {
								startedAt = t.Add(12 * time.Hour)
							}
						}
						if !startedAt.IsZero() {
							durMin := 0
							if dm, ok := jsonNumberInt(v["durationMinutes"]); ok && dm > 0 {
								durMin = dm
							} else if ds, ok := jsonNumberInt(v["duration"]); ok && ds > 0 {
								if ds > 300 {
									durMin = (ds + 30) / 60
								} else {
									durMin = ds
								}
							} else if endTS, ok := jsonNumberInt(v["endTimestamp"]); ok && hasTS && endTS > startTS {
								if endTS > 1e12 {
									durMin = int((int64(endTS) - int64(startTS)) / 60000)
								} else {
									durMin = (endTS - startTS) / 60
								}
							}
							var endedPtr *time.Time
							if durMin > 0 {
								t := startedAt.Add(time.Duration(durMin) * time.Minute)
								endedPtr = &t
							}
							var avgHRPtr, calPtr *int
							for _, k := range []string{"avgHr", "avg_hr", "averageHeartRate"} {
								if hr, ok := jsonNumberInt(v[k]); ok && hr > 0 {
									avgHRPtr = &hr
									break
								}
							}
							for _, k := range []string{"calories", "calorie", "calories_burned"} {
								if cal, ok := jsonNumberInt(v[k]); ok && cal > 0 {
									calPtr = &cal
									break
								}
							}
							sportName := jsonString(v["name"])
							if sportName == "" {
								sportName = jsonString(v["sport"])
							}
							actType, title := normalizeCorosSportType(sportType, sportName)
							if labelID == "" {
								labelID = fmt.Sprintf("ts-%d-%d", startedAt.Unix(), sportType)
							}
							rawJSON, _ := json.Marshal(v)
							out = append(out, CorosActivityRecord{
								LabelID:         labelID,
								SportType:       sportType,
								ActivityType:    actType,
								Title:           title,
								StartedAt:       startedAt,
								EndedAt:         endedPtr,
								DurationMinutes: durMin,
								AvgHR:           avgHRPtr,
								CaloriesBurned:  calPtr,
								RawPayload:      rawJSON,
							})
							return
						}
					}
					for _, child := range v {
						walk(child)
					}
				}
			}
			walk(raw)
			if len(out) > 0 {
				return out
			}
		}
	}

	// 2. Text / Markdown list format
	lines := strings.Split(trimmed, "\n")
	var out []CorosActivityRecord
	var current *CorosActivityRecord
	var blockLines []string

	flush := func() {
		if current == nil {
			return
		}
		if current.LabelID == "" && !current.StartedAt.IsZero() {
			current.LabelID = fmt.Sprintf("txt-%d-%d", current.StartedAt.Unix(), current.SportType)
		}
		if current.DurationMinutes > 0 && current.EndedAt == nil && !current.StartedAt.IsZero() {
			t := current.StartedAt.Add(time.Duration(current.DurationMinutes) * time.Minute)
			current.EndedAt = &t
		}
		rawBytes, _ := json.Marshal(map[string]any{
			"source":     "coros_mcp",
			"label_id":   current.LabelID,
			"sport_type": current.SportType,
			"raw_text":   strings.Join(blockLines, "\n"),
		})
		current.RawPayload = rawBytes
		if !current.StartedAt.IsZero() {
			out = append(out, *current)
		}
		current = nil
		blockLines = nil
	}

	for _, line := range lines {
		if m := reSportHeader.FindStringSubmatch(line); len(m) == 3 {
			flush()
			sportLabel := strings.TrimSpace(m[1])
			sportCode := 0
			if cm := reSportParenCode.FindStringSubmatch(sportLabel); len(cm) == 2 {
				sportCode, _ = strconv.Atoi(cm[1])
			}
			actType, title := normalizeCorosSportType(sportCode, sportLabel)
			startTime, _ := time.ParseInLocation("2006-01-02", m[2], loc)
			startTime = startTime.Add(12 * time.Hour)
			current = &CorosActivityRecord{
				SportType:    sportCode,
				ActivityType: actType,
				Title:        title,
				StartedAt:    startTime,
			}
			blockLines = []string{line}
			continue
		}
		if current == nil {
			continue
		}
		blockLines = append(blockLines, line)
		if m := reLabelIDKV.FindStringSubmatch(line); len(m) == 2 {
			current.LabelID = m[1]
		}
		if m := reSportTypeKV.FindStringSubmatch(line); len(m) == 2 {
			if code, err := strconv.Atoi(m[1]); err == nil {
				current.SportType = code
				current.ActivityType, current.Title = normalizeCorosSportType(code, current.Title)
			}
		}
		if m := reStartTSKV.FindStringSubmatch(line); len(m) == 2 {
			if ts, err := strconv.ParseInt(m[1], 10, 64); err == nil && ts > 0 {
				if ts > 1e12 {
					current.StartedAt = time.UnixMilli(ts).UTC()
				} else {
					current.StartedAt = time.Unix(ts, 0).UTC()
				}
			}
		} else if m := reDateTime.FindStringSubmatch(line); len(m) == 3 {
			if t, err := time.ParseInLocation("2006-01-02 15:04:05", m[1]+" "+m[2], loc); err == nil {
				current.StartedAt = t
			} else if t, err := time.ParseInLocation("2006-01-02 15:04", m[1]+" "+m[2], loc); err == nil {
				current.StartedAt = t
			}
		}
		if dur, ok := parseDurationMinutesFromText(line); ok && dur > 0 {
			current.DurationMinutes = dur
		}
		if m := reAvgHRKV.FindStringSubmatch(line); len(m) == 2 {
			if hr, err := strconv.Atoi(m[1]); err == nil && hr > 0 {
				current.AvgHR = &hr
			}
		}
		if m := reCaloriesKV.FindStringSubmatch(line); len(m) == 2 {
			if cal, err := strconv.Atoi(m[1]); err == nil && cal > 0 {
				current.CaloriesBurned = &cal
			}
		}
	}
	flush()
	return out
}

// ParseCorosActivitySummary enriches an activity record using queryActivitySummary output.
func ParseCorosActivitySummary(rec *CorosActivityRecord, text string) {
	if rec == nil || strings.TrimSpace(text) == "" {
		return
	}
	if strings.HasPrefix(strings.TrimSpace(text), "{") {
		var m map[string]any
		if json.Unmarshal([]byte(text), &m) == nil {
			if rec.AvgHR == nil {
				for _, k := range []string{"avgHr", "avg_hr", "averageHeartRate"} {
					if hr, ok := jsonNumberInt(m[k]); ok && hr > 0 {
						rec.AvgHR = &hr
						break
					}
				}
			}
			if rec.CaloriesBurned == nil {
				for _, k := range []string{"calories", "calorie", "calories_burned"} {
					if cal, ok := jsonNumberInt(m[k]); ok && cal > 0 {
						rec.CaloriesBurned = &cal
						break
					}
				}
			}
			return
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if rec.AvgHR == nil {
			if m := reAvgHRKV.FindStringSubmatch(line); len(m) == 2 {
				if hr, err := strconv.Atoi(m[1]); err == nil && hr > 0 {
					rec.AvgHR = &hr
				}
			}
		}
		if rec.CaloriesBurned == nil {
			if m := reCaloriesKV.FindStringSubmatch(line); len(m) == 2 {
				if cal, err := strconv.Atoi(m[1]); err == nil && cal > 0 {
					rec.CaloriesBurned = &cal
				}
			}
		}
		if rec.DurationMinutes == 0 {
			if dur, ok := parseDurationMinutesFromText(line); ok && dur > 0 {
				rec.DurationMinutes = dur
				t := rec.StartedAt.Add(time.Duration(dur) * time.Minute)
				rec.EndedAt = &t
			}
		}
	}
}

// SyncCorosForUser syncs daily health metrics, sleep, and workouts from COROS MCP for userID.
func (s *Service) SyncCorosForUser(ctx context.Context, userID string, days int) (*SyncCorosResult, error) {
	if days <= 0 || days > 30 {
		days = 7
	}
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		return nil, err
	}
	accessToken, mcpURL, err := s.ensureFreshCorosToken(ctx, secrets)
	if err != nil {
		s.repo.MarkCorosSyncResult(ctx, userID, err)
		return nil, err
	}

	session, err := s.corosClient.OpenSession(ctx, mcpURL, accessToken)
	if err != nil {
		s.repo.MarkCorosSyncResult(ctx, userID, err)
		return nil, err
	}

	now := time.Now()
	endDate := now.Format("20060102")
	startDate := now.AddDate(0, 0, -(days - 1)).Format("20060102")

	res := &SyncCorosResult{}
	sources := secrets.SyncSources
	dailyByDate := map[string]*GarminDailyPayload{}

	if sources.HasDailyActivitySource("coros") {
		if healthTxt, toolErr := session.CallTool(ctx, "queryDailyHealthData", map[string]any{
			"startDate": startDate,
			"endDate":   endDate,
			"metrics":   "all",
		}); toolErr != nil {
			res.Warnings = append(res.Warnings, "Salut diària COROS: "+toolErr.Error())
		} else {
			for _, d := range ParseCorosDailyHealth(healthTxt) {
				mergeDailyEntry(dailyByDate, d)
			}
		}

		if sleepTxt, toolErr := session.CallTool(ctx, "querySleepOverview", map[string]any{
			"startDate": startDate,
			"endDate":   endDate,
		}); toolErr != nil {
			res.Warnings = append(res.Warnings, "Son COROS: "+toolErr.Error())
		} else {
			for _, d := range ParseCorosSleepOverview(sleepTxt) {
				mergeDailyEntry(dailyByDate, d)
			}
		}

		for _, d := range sortedDailySlice(dailyByDate) {
			if err := s.repo.UpsertDailyActivity(ctx, userID, d); err != nil {
				s.repo.MarkCorosSyncResult(ctx, userID, err)
				return nil, err
			}
			res.DailySynced++
		}
	}

	if sources.HasStrengthSource("coros") || sources.HasCardioSource("coros") {
		sportTxt, sportErr := session.CallTool(ctx, "querySportRecords", map[string]any{
			"startDate": startDate,
			"endDate":   endDate,
			"limit":     50,
		})
		if sportErr != nil {
			if len(res.Warnings) > 0 && res.DailySynced == 0 {
				s.repo.MarkCorosSyncResult(ctx, userID, sportErr)
				return nil, sportErr
			}
			res.Warnings = append(res.Warnings, "Activitats COROS: "+sportErr.Error())
		} else {
			activities := ParseCorosSportRecords(sportTxt, time.Local)
			enriched := 0
			for i := range activities {
				rec := &activities[i]
				isStr := IsWearableStrengthType(rec.ActivityType)
				if (isStr && !sources.HasStrengthSource("coros")) || (!isStr && !sources.HasCardioSource("coros")) {
					continue
				}
				if (rec.AvgHR == nil || rec.CaloriesBurned == nil) && rec.LabelID != "" && rec.SportType > 0 && enriched < 15 {
					if sumTxt, sumErr := session.CallTool(ctx, "queryActivitySummary", map[string]any{
						"labelId":   rec.LabelID,
						"sportType": rec.SportType,
					}); sumErr == nil {
						ParseCorosActivitySummary(rec, sumTxt)
					}
					enriched++
				}
				merged, upErr := s.repo.UpsertWearableWorkoutWithFusion(
					ctx, userID, "coros", rec.LabelID, rec.ActivityType, rec.Title,
					rec.StartedAt, rec.EndedAt, rec.DurationMinutes, rec.AvgHR, rec.CaloriesBurned, rec.RawPayload,
				)
				if upErr != nil {
					s.repo.MarkCorosSyncResult(ctx, userID, upErr)
					return nil, upErr
				}
				res.WorkoutsSynced++
				if merged {
					res.Merged++
				}
			}
		}
	}

	s.repo.MarkCorosSyncResult(ctx, userID, nil)
	return res, nil
}
