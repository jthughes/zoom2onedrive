package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/joho/godotenv"
	"github.com/jthughes/zoom2onedrive/internal/onedrive"
	"github.com/jthughes/zoom2onedrive/internal/zoom"
)

type Config struct {
	Zoom struct {
		ApiKey string
	}
	OneDrive onedrive.OneDriveConfig
}

func middlewareLogRoute(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Println(r.URL.EscapedPath(), ": received request from", r.RemoteAddr)
		next.ServeHTTP(w, r)
	})
}

func main() {
	const port = "8080"

	fmt.Println("Started")
	godotenv.Load("../../.env.zto")

	cfg := Config{
		Zoom: struct{ ApiKey string }{
			ApiKey: os.Getenv("ZOOM_API_TOKEN"),
		},
		OneDrive: onedrive.InitOneDrive(),
	}

	// cfg.OneDrive.UploadFileToFolder("", "")
	fmt.Println("Creating new mux")
	mux := http.NewServeMux()

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: middlewareLogRoute(mux),
	}

	fmt.Println("Registering endpoints")
	fmt.Println("- POST /zoom/wh/recording-complete")
	fmt.Println("- GET /onedrive/register")
	fmt.Println("- GET /onedrive/callback")
	fmt.Println("- GET /onedrive/test/upload/gospel")
	fmt.Println("- GET /test")

	mux.HandleFunc("POST /zoom/wh/recording-complete", cfg.handlerZoomWebhook)
	mux.HandleFunc("GET /onedrive/register", cfg.handlerOnedriveRegistration)
	mux.HandleFunc("GET /onedrive/callback", cfg.handlerOnedriveCallback)

	mux.HandleFunc("GET /onedrive/test/upload/gospel", cfg.handlerOnedriveTestUpload)

	mux.HandleFunc("GET /test", func(w http.ResponseWriter, _ *http.Request) {
		// log.Println("/test: Received request")
		io.WriteString(w, "Zoom 2 Onedrive")
	})

	fmt.Println("Started")
	log.Printf("Serving on port: %s\n", port)
	log.Fatal(srv.ListenAndServe())

}

func (cfg Config) ManageRecording(payload zoom.PayloadRecordingCompleted, downloadToken string) {
	log.Println("Start syncing Recording")

	// log.Printf("%+v\n", payload)

	toDownload := []string{"shared_screen_with_speaker_view", "audio_only"}

	for _, file := range payload.Object.RecordingFiles {
		if slices.Contains(toDownload, file.RecordingType) == false {
			log.Printf("%s recording type available - Skipped\n", file.RecordingType)
			continue
		}
		log.Printf("%s recording type availabvle - Downloading!", file.RecordingType)
		log.Printf("%+v\n", file)

		// Download recording
		req, err := http.NewRequest("GET", file.DownloadURL, nil)
		if err != nil {
			log.Printf("Failed to create GET request: %s\n", err)
		}
		req.Header.Set("Content-Type", "appliccation/json")
		req.Header.Set("authorization", fmt.Sprintf("Bearer %s", downloadToken))

		client := &http.Client{}
		res, err := client.Do(req)
		if err != nil {
			// err
			log.Printf("Failed to perform GET request: %s\n", err)
		}
		defer res.Body.Close()

		data, err := io.ReadAll(res.Body)
		if err != nil {
			// err
			log.Printf("Failed to read response body: %s\n", err)
		}

		// Save to temp file
		downloadPath := filepath.Join(os.TempDir(), file.ID)
		err = os.WriteFile(downloadPath, data, 0644)
		if err != nil {
			// err
			log.Printf("Failed to save file: %s\n", err)
		}
		// defer os.Remove(downloadPath)

		// cfg.OneDrive.UploadFileToFolder(downloadPath, "")

	}

}
