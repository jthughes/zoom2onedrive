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

	"github.com/jthughes/zoom2onedrive/internal/onedrive"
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

	// data := url.Values{}
	// data.Set("client_id=%s", cfg.OneDrive.AppID)
	// data.Set("response_type=%s", "code")
	// data.Set("redirect_uri=%s", redirectURL.String())
	// data.Set("response_mode=%s", "query")
	// data.Set("scope=%s", url.PathEscape(strings.Join(cfg.OneDrive.Scopes, " ")))
	// data.Set("state=%s", secretState)
	// query := data.Encode()

	// scope := ".default"
	scope := strings.Join(cfg.OneDrive.Scopes, " ")
	log.Println("-> scope:", scope)
	log.Println("-> scope:", url.PathEscape(scope))
	u := cfg.OneDrive.LoginURL.JoinPath("authorize")
	query := u.Query()
	query.Add("client_id", cfg.OneDrive.AppID)
	query.Add("response_type", "code")
	query.Add("redirect_uri", redirectURL.String())
	query.Add("response_mode", "query")
	query.Add("scope", url.PathEscape(scope))
	query.Add("state", secretState)
	u.RawQuery = query.Encode()

	cfg.OneDrive.CallbackState = secretState
	log.Printf("-> Redirecting request to %s/%s", u.Host, u.Path)
	// log.Printf("-> Redirecting request to %s", u.String())
	http.Redirect(w, r, u.String(), http.StatusFound)

}

// Configures tenant id if unset
func (cfg *Config) handlerOnedriveCallback(w http.ResponseWriter, r *http.Request) {
	// log.Println(*r)
	if r.FormValue("state") != cfg.OneDrive.CallbackState {
		// err
		respondWithError(w, http.StatusForbidden, http.StatusText(http.StatusForbidden), fmt.Errorf("callback query paremeters did not match"))
		cfg.OneDrive.CallbackState = ""
		return
	}
	cfg.OneDrive.CallbackState = ""
	// log.Println(r.URL)

	if r.Form.Has("error") {
		respondWithError(w, http.StatusNoContent, http.StatusText(http.StatusNoContent), nil)
		log.Println("-> Callback reports error:", r.Form.Get("error_description"))
		return
	} else if r.Form.Has("code") != true {
		respondWithError(w, http.StatusBadRequest, http.StatusText(http.StatusBadRequest), nil)
		log.Println("-> Callback does not contain code in query")
		return
	}

	code := r.FormValue("code")
	log.Println("-> code:", code)

	redirectURL := url.URL{
		Scheme: "https",
		Host:   "zwh.jeremythughes.com",
		Path:   "onedrive/callback",
	}

	data := url.Values{}
	data.Set("client_id", cfg.OneDrive.AppID)
	data.Set("grant_type", "authorization_code")
	data.Set("scope", url.PathEscape(strings.Join(cfg.OneDrive.Scopes, " ")))
	data.Set("code", code)
	data.Set("redirect_uri", redirectURL.String())
	// data.Set("client_secret", cfg.OneDrive.AppClientSecret)

	// log.Println("-> data:", data)
	u := cfg.OneDrive.LoginURL.JoinPath("token")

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
		var body any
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
	log.Println("token:", cfg.OneDrive.AccessToken)

	log.Println("-> Succesfully acquired access and refresh tokens")

}

// Configures tenant id if unset
func (cfg *Config) handlerOnedriveTestUpload(w http.ResponseWriter, r *http.Request) {

	// Check that this endpoint can be called?

	if cfg.OneDrive.TargetDriveID == "" {
		query := url.Values{}
		query.Set("$select", "name,id")
		resp, err := cfg.OneDrive.GraphAPIRequest(http.MethodGet, onedrive.BasePathApproot, "", query.Encode())
		if err != nil {
			log.Printf("-> failed to get approot: %s", err)
			return
		}
		defer resp.Body.Close()

		type driveNameID struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}

		root := driveNameID{}

		onedrive.GetResponseBody(resp.Body, &root)

		cfg.OneDrive.TargetDriveID = root.ID
	}

	err := cfg.OneDrive.CreateAppFolders()
	if err != nil {
		log.Printf("-> error: %s\n", err)
		return
	}

	// Upload file to target folder
	cfg.OneDrive.UploadFileToFolder(".", "testfile.mp4", onedrive.TargetGospelTalks)
}
