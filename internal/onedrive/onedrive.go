package onedrive

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
)

type OneDriveConfig struct {
	// Client        *graph.GraphServiceClient
	AppID           string
	AppTenantID     string
	AppClientSecret string
	TargetTenantID  string
	TargetDriveID   string
	// FolderID       string
	// BaseURL       string
	CallbackState string
	AccessToken   string
	RefreshToken  string
}

type Environment int

const (
	AppID Environment = iota
	AppTenantID
	AppClientSecret
	TargetTenantID
	TargetDriveID
	// TargetFolderID
)

var environmentName = map[Environment]string{
	AppID:           "GRAPH_APP_ID",
	AppTenantID:     "GRAPH_APP_TENANT_ID",
	AppClientSecret: "GRAPH_APP_CLIENT_SECRET_VALUE",
	TargetTenantID:  "GRAPH_TARGET_TENANT_ID",
	TargetDriveID:   "GRAPH_TARGET_DRIVE_ID",
}

func (e Environment) String() string {
	return environmentName[e]
}

func InitOneDrive() OneDriveConfig {

	env := map[Environment]string{
		AppID:           os.Getenv("GRAPH_APP_ID"),
		AppTenantID:     os.Getenv("GRAPH_APP_TENANT_ID"),
		AppClientSecret: os.Getenv("GRAPH_APP_CLIENT_SECRET_VALUE"),
		TargetTenantID:  os.Getenv("GRAPH_TARGET_TENANT_ID"),
		// TargetDriveID:   os.Getenv("GRAPH_TARGET_DRIVE_ID"),
		// TargetFolderID:  os.Getenv("GRAPH_TARGET_FOLDER_ID"),
	}

	for key, value := range env {
		if value == "" && key != TargetTenantID {
			log.Fatalf("Environment Variable '%s' Not Set\n", key)
		}
	}

	log.Println("Environment Loaded")

	return OneDriveConfig{
		// Client:        graphClient,
		AppID:           env[AppID],
		AppTenantID:     env[AppTenantID],
		AppClientSecret: env[AppClientSecret],
		TargetTenantID:  env[TargetTenantID],
		TargetDriveID:   env[TargetDriveID],

		// FolderID:    env[FolderID],

		// BaseURL:        "https://graph.microsoft.com/v1.0",
		CallbackState: "",
	}

}

// https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/long-running-actions?view=odsp-graph-online
// func (graph OneDriveConfig) UploadFileToFolder(downloadPath, filename string) {
//
// 	file, err := os.Open(downloadPath)
// 	if err != nil {
// 		log.Fatalln("Error opening file")
// 	}
// 	defer file.Close()
// 	log.Println("Opened File")
//
// 	// POST request to upload file to target
// 	uploadURL, err := graph.requestUpload(filename)
// 	if err != nil {
// 		log.Println(err)
// 		return
// 	}
//
// 	// https://learn.microsoft.com/en-us/onedrive/developer/rest-api/api/driveitem_createuploadsession?view=odsp-graph-online
// 	// New Request (PUT) - don't include auth header, only in POST
// 	err = graph.uploadFileToURL(file, uploadURL)
// 	if err != nil {
// 		log.Println(err)
// 		return
// 	}
//
// 	// Check for file confliect response (409), or resume disconnected upload
//
// }

func Request(request string, endpoint string, body any) (*http.Response, error) {
	var buf bytes.Buffer
	if body != nil {
		err := json.NewEncoder(&buf).Encode(body)
		if err != nil {
			return nil, fmt.Errorf("failed to do request: %w", err)
		}
	}

	client := http.DefaultClient
	req, err := http.NewRequest(request, endpoint, &buf)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	// req.Header.Add("Authorization", fmt.Sprintf("Bearer %s", s.accessToken))
	// /

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to do request: %w", err)
	}
	return resp, err
}

//
// func (graph OneDriveConfig) requestUpload(filename string) (string, error) {
// 	type RequestUploadBodyItem struct {
// 		ConflictBehaviour string `json:"@microsoft.graph.conflictBehavior"`
// 		Name              string `json:"name"`
// 	}
// 	type RequestUploadBody struct {
// 		Item RequestUploadBodyItem `json:"item"`
// 	}
// 	uploadBody := RequestUploadBody{
// 		Item: RequestUploadBodyItem{
// 			Name:              filename,
// 			ConflictBehaviour: "rename",
// 		},
// 	}
//
// 	endpoint := fmt.Sprintf("%s/drives/%s/items/%s:/%s:/createUploadSession", graph.BaseURL, graph.DriveID, graph.FolderID, filename)
//
// 	res, err := Request("POST", endpoint, uploadBody)
//
// 	// Should be 200 OK.
// 	type ResponseCreateUploadSession struct {
// 		UploadUrl          string `json:"uploadUrl"`
// 		ExpirationDateTime string `json:"expirationDateTime"`
// 	}
//
// 	if res.StatusCode != http.StatusOK {
// 		return "", fmt.Errorf("failed to request upload: %d %s", res.StatusCode, res.Status)
// 	}
//
// 	var respBody ResponseCreateUploadSession
// 	err = json.NewDecoder(res.Body).Decode(&respBody)
// 	if err != nil {
// 		return "", fmt.Errorf("failed to decode request body: %w\n", err)
// 	}
// 	return respBody.UploadUrl, nil
// }
//
// func (graph OneDriveConfig) uploadFileToURL(file *os.File, uploadURL string) error {
// 	const byteRangeSizeUnit = 327680
// 	const byteRangeSize = byteRangeSizeUnit * 32
//
// 	nextByte := int64(0)
//
// 	fileInfo, err := file.Stat()
// 	if err != nil {
// 		return fmt.Errorf("failed to get file info: %w", err)
// 	}
// 	totalBytes := fileInfo.Size()
//
// 	client := http.DefaultClient
//
// 	fileReader := bufio.NewReader(file)
//
// 	for nextByte < totalBytes {
// 		fragmentSize := min(byteRangeSize, totalBytes-nextByte)
//
// 		data := make([]byte, fragmentSize)
// 		fileReader.Read(data)
//
// 		buffer := bytes.NewBuffer(data)
//
// 		req, err := http.NewRequest("PUT", uploadURL, buffer)
// 		if err != nil {
// 			return fmt.Errorf("failed to create request: %w", err)
// 		}
// 		req.Header.Add("Content-Length", fmt.Sprintf("%d", fragmentSize))
// 		req.Header.Add("Content-Range", fmt.Sprintf("bytes %d-%d/%d", nextByte, fragmentSize-1, totalBytes))
//
// 		resp, err := client.Do(req)
// 		if err != nil {
// 			return fmt.Errorf("failed to do request: %w", err)
// 		}
//
// 		if resp.StatusCode == http.StatusAccepted {
// 			// Continue upload
// 			// 202 Accepted
// 			type ResponseePutUpload struct {
// 				ExpirationDateTime string   `json:"expirationDateTime"`
// 				NextExpectedRanges []string `json:"nextExpectedRanges"`
// 			}
// 			nextByte += fragmentSize
//
// 		} else if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
// 			// Upload completed
// 			type ResponseUploaded struct {
// 				ID   string `json:"id"`
// 				Name string `json:"name"`
// 				Size int    `json:"size"`
// 				File any    `json:"file"`
// 			}
// 			break
// 		} else {
// 			// error
// 			return fmt.Errorf("received error: %d %s", resp.StatusCode, resp.Status)
// 		}
// 	}
// 	return nil
// }
