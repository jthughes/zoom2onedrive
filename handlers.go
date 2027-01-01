package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/jthughes/zoom2onedrive/internal/zoom"
)

func (cfg Config) handlerZoomWebhook(w http.ResponseWriter, r *http.Request) {
	log.Println("/wh/recording-complete: Received request")

	bodydata, err := io.ReadAll(r.Body)
	if err != nil {
		// error response
		log.Printf("Failed to read request body: %s\n", err)
	}

	//	Test signatures
	if err := zoom.ValidateSender(r, bodydata, cfg.Zoom.ApiKey); err != nil {
		log.Println("Error: Unrecognised Sender signature")
		respondWithError(w, http.StatusUnauthorized, http.StatusText(http.StatusUnauthorized), err)
		return
	}

	whBody := zoom.WebhookBody{}
	err = json.Unmarshal(bodydata, &whBody)
	if err != nil {
		log.Println("Error: Failed to process request body")
		respondWithError(w, http.StatusUnauthorized, http.StatusText(http.StatusUnauthorized), err)
		return
	}

	if whBody.Event == "endpoint.url_validation" {
		log.Println("Starting Validation of Webhook")
		zoom.ValidateZoomWebhook(w, whBody, cfg.Zoom.ApiKey)
		return
	}

	if whBody.Event != "recording.completed" {
		log.Println("Acknowledged Unexpected Webhook")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Acknoweldege webhook
	log.Println("Processing Recording Completed webhook")
	w.WriteHeader(http.StatusNoContent)

	payload := zoom.PayloadRecordingCompleted{}
	err = json.Unmarshal(whBody.Payload, &payload)
	if err != nil {
		// err
		log.Printf("Failed to unmarshal request body to payload struct: %s\n", err)
		return
	}
	//	Start download go routine
	go cfg.ManageRecording(payload, whBody.DownloadToken)
}

func (cfg *Config) handlerOnedriveRegistration(w http.ResponseWriter, r *http.Request) {
	if cfg.OneDrive.TargetTenantID != "" {
		respondWithError(w, http.StatusForbidden, http.StatusText(http.StatusForbidden), nil)
		return
	}

	redirectURL := url.URL{
		Scheme: "https",
		Host:   "zwh.jeremythughes.com",
		Path:   "onedrive/callback",
	}

	secretState := rand.Text()

	builder := strings.Builder{}

	fmt.Fprintf(&builder, "client_id=%s", cfg.OneDrive.AppID)
	fmt.Fprintf(&builder, "&response_type=%s", "code")
	fmt.Fprintf(&builder, "&redirect_uri=%s", redirectURL.String())
	fmt.Fprintf(&builder, "&response_mode=%s", "query")
	fmt.Fprintf(&builder, "&scope=%s", url.PathEscape("offline_access Files.Read.All Files.ReadWrite.All"))
	fmt.Fprintf(&builder, "&state=%s", secretState)

	query := builder.String()

	u := url.URL{
		Scheme:   "https",
		Host:     "login.microsoftonline.com",
		Path:     "common/oauth2/v2.0/authorize",
		RawQuery: query,
	}
	cfg.OneDrive.CallbackState = secretState
	log.Printf("-> Redirecting request to %s/%s", u.Host, u.Path)
	http.Redirect(w, r, u.String(), http.StatusFound)

}

// Configures tenant id if unset
func (cfg *Config) handlerOnedriveCallback(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("state") != cfg.OneDrive.CallbackState {
		// err
		respondWithError(w, http.StatusForbidden, http.StatusText(http.StatusForbidden), fmt.Errorf("callback query paremeters did not match"))
		cfg.OneDrive.CallbackState = ""
		return
	}
	cfg.OneDrive.CallbackState = ""

	code := r.FormValue("code")

	redirectURL := url.URL{
		Scheme: "https",
		Host:   "zwh.jeremythughes.com",
		Path:   "onedrive/callback",
	}

	data := url.Values{}
	data.Set("client_id", cfg.OneDrive.AppID)
	data.Set("grant_type", "authorization_code")
	data.Set("scope", url.PathEscape("Files.ReadWrite.All"))
	data.Set("code", code)
	data.Set("redirect_uri", redirectURL.String())
	// data.Set("client_secret", cfg.OneDrive.AppClientSecret)

	u := url.URL{
		Scheme: "https",
		Host:   "login.microsoftonline.com",
		Path:   "common/oauth2/v2.0/token",
	}

	log.Println("-> Sending POST to", u.String())

	client := &http.Client{}

	req, err := http.NewRequest(http.MethodPost, u.String(), strings.NewReader(data.Encode()))
	if err != nil {
		// err?
		log.Println("failed to create post request for /token endpoint:", err)
		return
	}
	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		// err?
		log.Println("failed to send post request to /token endpoint:", err)
		return
	}
	if resp.StatusCode != http.StatusOK {
		log.Println("/token response not OK:", resp.Status)
		var body interface{}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		log.Println(body)
		return
	}

	log.Println("-> Successfully received token response")

	type TokenResponseBody struct {
		TokenType         string `json:"token_type"`
		Scope             string `json:"scope"`
		ExpiresIn         int    `json:"expires_in"`
		ExtendedExpiresIn int    `json:"ext_expires_in"`
		AccessToken       string `json:"access_token"`
		RefreshToken      string `json:"refresh_token"`
	}

	bodydata, err := io.ReadAll(resp.Body)
	if err != nil {
		// error response
		log.Printf("Failed to read response body: %s\n", err)
		return
	}

	body := TokenResponseBody{}
	err = json.Unmarshal(bodydata, &body)
	if err != nil {
		log.Println("Error: Failed to process response body:", err)
		return
	}

	cfg.OneDrive.AccessToken = body.AccessToken
	cfg.OneDrive.RefreshToken = body.RefreshToken

	log.Println("-> Succesfully acquired access and refresh tokens")

}
