package onedrive

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
)

type OneDriveConfig struct {
	// Client        *graph.GraphServiceClient
	AppID           string
	AppTenantID     string
	AppClientSecret string
	TargetTenantID  string
	TargetDriveID   string
	TargetFolderIDs map[UploadTarget]string
	// FolderID       string
	// BaseURL       string
	CallbackState string
	AccessToken   string
	RefreshToken  string
	Scopes        []string
	LoginURL      url.URL
	GraphURL      url.URL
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
		Scopes: []string{
			// "offline_access",
			"Files.ReadWrite.AppFolder",
			// "User.Read",
		},
		LoginURL: url.URL{
			Scheme: "https",
			Host:   "login.microsoftonline.com",
			Path:   "common/oauth2/v2.0/",
		},
		GraphURL: url.URL{
			Scheme: "https",
			Host:   "graph.microsoft.com",
			Path:   "v1.0",
		},
		TargetFolderIDs: map[UploadTarget]string{},
		// FolderID:    env[FolderID],

		// BaseURL:        "https://graph.microsoft.com/v1.0",
		CallbackState: "",
	}

}

type UploadTarget int

const (
	TargetGospelTalks UploadTarget = iota
	TargetMemorialMeetings
	TargetBibleClasses
)

var uploadTargetName = map[UploadTarget]string{
	TargetGospelTalks:      "Gospel Talks",
	TargetMemorialMeetings: "Memorial Meetings",
	TargetBibleClasses:     "Bible Classes",
}

func (target UploadTarget) String() string {
	return uploadTargetName[target]
}

var UploadTargetEnum = map[string]UploadTarget{
	"Gospel Talks":      TargetGospelTalks,
	"Memorial Meetings": TargetMemorialMeetings,
	"Bible Classes":     TargetBibleClasses,
}

type APIBasePath string

const (
	BasePathApproot APIBasePath = "/drive/special/approot"
	BasePathDrive   APIBasePath = "/drive"
)

// body should be a struct with json tags
func (onedrive OneDriveConfig) GraphAPIRequestWithJSON(httpmethod string, basepath APIBasePath, path string, query string, payloadStruct any) (*http.Response, error) {
	u := onedrive.GraphURL.JoinPath(string(basepath), path)
	if query != "" {
		u.RawQuery = query
	}

	log.Printf("-> Sending %s to %s\n", httpmethod, u.String())

	client := &http.Client{}

	var req *http.Request
	var err error

	if payloadStruct != nil {

		data, err := json.Marshal(payloadStruct)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal payloadStruct to json: %w", err)
		}
		body := bytes.NewReader(data)
		req, err = http.NewRequest(httpmethod, u.String(), body)
		req.Header.Set("Content-Type", "application/json")
	} else {
		req, err = http.NewRequest(httpmethod, u.String(), nil)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", onedrive.AccessToken))

	resp, err := client.Do(req)
	if err != nil {
		// err?
		return nil, fmt.Errorf("failed to send post request to %s endpoint: %s\n", u.EscapedPath(), err)
	}

	log.Printf("-> Successfully received %s response: %s\n", u.EscapedPath(), resp.Status)

	return resp, nil
}

func (onedrive OneDriveConfig) GraphAPIRequest(httpmethod string, basepath APIBasePath, path string, query string) (*http.Response, error) {
	return onedrive.GraphAPIRequestWithJSON(httpmethod, basepath, path, query, nil)
}

func GetResponseBody(body io.ReadCloser, out any) error {
	bodydata, err := io.ReadAll(body)
	if err != nil {
		// error response
		return fmt.Errorf("Failed to read response body: %w", err)
	}

	err = json.Unmarshal(bodydata, out)
	if err != nil {
		return fmt.Errorf("Error: Failed to process response body: %w", err)
	}
	return nil
}

func (odcfg *OneDriveConfig) CreateAppFolders() error {
	paths := []string{
		"Gospel Talks",
		"Memorial Meetings",
		"Bible Classes",
	}

	// Get list of subfolders in App Folder (approot)
	query := url.Values{}
	query.Set("$select", "name,id")
	resp, err := odcfg.GraphAPIRequest(http.MethodGet, BasePathApproot, "/children", query.Encode())
	if err != nil {
		return fmt.Errorf("-> error: %s\n", err)
	}
	defer resp.Body.Close()

	type FolderResult struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}

	body := struct {
		Folders []FolderResult `json:"value"`
	}{}

	err = GetResponseBody(resp.Body, &body)
	if err != nil {
		return err
	}

	log.Println(body.Folders)

	// Check for expected folders, and create any missing
	for _, path := range paths {
		created := false
		for _, folder := range body.Folders {
			if folder.Name == path {
				// Folder exists
				created = true
				odcfg.TargetFolderIDs[UploadTargetEnum[folder.Name]] = folder.ID
				break
			}
		}
		if created {
			// Folder exists
			continue
		}
		// Path does not already exist

		// Create folder
		log.Printf("-> Creating folder '%s'\n", path)
		postResp, err := odcfg.GraphAPIRequestWithJSON(
			http.MethodPost,
			BasePathDrive,
			fmt.Sprintf("items/%s/children", odcfg.TargetDriveID),
			"",
			struct {
				Name              string   `json:"name"`
				Folder            struct{} `json:"folder"`
				ConflictBehaviour string   `json:"@microsoft.graph.conflictBehavior"`
			}{
				Name:              path,
				Folder:            struct{}{},
				ConflictBehaviour: "rename",
			})
		if err != nil {
			return fmt.Errorf("-> failed to create folder at '%s': %s\n", path, err)
		}
		defer postResp.Body.Close()
		// log.Println("-> Get Folder Response Status:", postResp.Status)
		if postResp.StatusCode == http.StatusCreated {
			// log.Printf("-> created location '%s'\n", path)
		} else {
			log.Printf("-> error creating location '%s': %s\n", path, postResp.Status)
			respBody, err := io.ReadAll(postResp.Body)
			if err != nil {
				return fmt.Errorf("-> error reading error body: %s\n", err)
			}
			log.Printf("-> error body: %s\n", respBody)
		}

		newFolder := FolderResult{}

		err = GetResponseBody(postResp.Body, &newFolder)
		if err != nil {
			return err
		}
		odcfg.TargetFolderIDs[UploadTargetEnum[newFolder.Name]] = newFolder.ID
	}

	return nil
}

// https://learn.microsoft.com/en-us/onedrive/developer/rest-api/concepts/long-running-actions?view=odsp-graph-online
func (odcfg OneDriveConfig) UploadFileToFolder(downloadPath, filename string, targetFolder UploadTarget) {

	file, err := os.Open(path.Join(downloadPath, filename))
	if err != nil {
		log.Fatalln("Error opening file")
	}
	defer file.Close()
	log.Println("Opened File")

	// POST request to upload file to target
	uploadURL, err := odcfg.requestUpload(filename, targetFolder)
	if err != nil {
		log.Println(err)
		return
	}
	log.Printf("-> Received uploadURL: %s\n", uploadURL)
	// https://learn.microsoft.com/en-us/onedrive/developer/rest-api/api/driveitem_createuploadsession?view=odsp-graph-online
	// New Request (PUT) - don't include auth header, only in POST
	err = odcfg.uploadFileToURL(file, uploadURL)
	if err != nil {
		log.Println(err)
		return
	}

	// Check for file confliect response (409), or resume disconnected upload

}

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

func (odcfg OneDriveConfig) requestUpload(filename string, targetFolder UploadTarget) (string, error) {
	type RequestUploadBodyItem struct {
		ConflictBehaviour string `json:"@microsoft.graph.conflictBehavior"`
		Name              string `json:"name"`
	}
	type RequestUploadBody struct {
		Item RequestUploadBodyItem `json:"item"`
	}
	uploadBody := RequestUploadBody{
		Item: RequestUploadBodyItem{
			Name:              filename,
			ConflictBehaviour: "rename",
		},
	}

	resp, err := odcfg.GraphAPIRequestWithJSON(
		http.MethodPost,
		BasePathDrive,
		fmt.Sprintf("items/%s:/%s:/createUploadSession", odcfg.TargetFolderIDs[targetFolder], filename),
		"",
		uploadBody,
	)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	//
	// 	endpoint := fmt.Sprintf("%s/drives/%s/items/%s:/%s:/createUploadSession", graph.BaseURL, graph.DriveID, graph.FolderID, filename)
	//
	// 	res, err := Request("POST", endpoint, uploadBody)

	// Should be 200 OK.
	type ResponseCreateUploadSession struct {
		UploadUrl          string `json:"uploadUrl"`
		ExpirationDateTime string `json:"expirationDateTime"`
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to request upload: %d %s", resp.StatusCode, resp.Status)
	}

	respBody := ResponseCreateUploadSession{}
	err = GetResponseBody(resp.Body, &respBody)
	if err != nil {
		return "", err
	}
	// var respBody ResponseCreateUploadSession
	// err = json.NewDecoder(res.Body).Decode(&respBody)
	// if err != nil {
	// 	return "", fmt.Errorf("failed to decode request body: %w\n", err)
	// }
	return respBody.UploadUrl, nil
}

func (graph OneDriveConfig) uploadFileToURL(file *os.File, uploadURL string) error {
	const byteRangeSizeUnit = 327680
	const byteRangeSize = byteRangeSizeUnit * 32

	nextByte := int64(0)

	fileInfo, err := file.Stat()
	if err != nil {
		return fmt.Errorf("failed to get file info: %w", err)
	}
	// fi, err := os.Stat(filename)
	// if err != nil {
	// 	return fmt.Errorf("failed to get file info: %w", err)
	// }
	// log.Println("filesize:", fi.Size())

	totalBytes := fileInfo.Size()
	log.Printf("File to upload: %d\n", totalBytes)

	client := http.DefaultClient

	fileReader := bufio.NewReader(file)

	log.Println("-> Beginning file upload...")
	for nextByte < totalBytes {
		fragmentSize := min(byteRangeSize, totalBytes-nextByte)

		data := make([]byte, fragmentSize)
		fileReader.Read(data)
		// log.Println("data:", string(data))

		buffer := bytes.NewBuffer(data)

		req, err := http.NewRequest("PUT", uploadURL, buffer)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}
		req.Header.Add("Content-Length", fmt.Sprintf("%d", fragmentSize))
		req.Header.Add("Content-Range", fmt.Sprintf("bytes %d-%d/%d", nextByte, fragmentSize-1, totalBytes))

		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("failed to do request: %w", err)
		}
		defer resp.Body.Close()
		log.Println("Sending Packet...")
		if resp.StatusCode == http.StatusAccepted {
			log.Println("Fragment accepting, continuing upload...")
			// Continue upload
			// 202 Accepted
			type ResponseePutUpload struct {
				ExpirationDateTime string   `json:"expirationDateTime"`
				NextExpectedRanges []string `json:"nextExpectedRanges"`
			}
			nextByte += fragmentSize

		} else if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
			log.Println("Upload is complete!")
			// Upload completed
			type ResponseUploaded struct {
				ID   string `json:"id"`
				Name string `json:"name"`
				Size int    `json:"size"`
				File any    `json:"file"`
			}
			respBody := ResponseUploaded{}
			err = GetResponseBody(resp.Body, &respBody)
			if err != nil {
				return err
			}
			log.Println(respBody)
			break
		} else {
			// error
			log.Println("Received unexpected response")
			return fmt.Errorf("received error: %d %s", resp.StatusCode, resp.Status)
		}
	}
	return nil
}
