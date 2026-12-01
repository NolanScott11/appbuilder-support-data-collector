package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

// uploadTimeout limits how long the upload of a support data zip may take.
const uploadTimeout = time.Hour

// supportFiles are the project files collected for support, relative to the project folder.
// The project's .appDef file is collected as well.
var supportFiles = []string{
	"config/settings.json",
	"project/data/project.db",
	"project/images/icon.png",
	"support/logs/app.log",
}

// Codes returned by GetUploadAccess. The frontend turns them into localized messages.
const (
	ErrInvalidURL   = "invalid_url"
	ErrUnreachable  = "unreachable"
	ErrAccessDenied = "access_denied"
	ErrInvalidToken = "invalid_token"
	ErrReplaced     = "replaced"
)

// UploadAccessError's message is a code the frontend can localize. Err is the detail, for logs only.
type UploadAccessError struct {
	Code string
	Err  error
}

func (e *UploadAccessError) Error() string { return e.Code }
func (e *UploadAccessError) Unwrap() error { return e.Err }

func accessError(code string, err error) error {
	log.Printf("upload access failed (%s): %v", code, err)
	return &UploadAccessError{Code: code, Err: err}
}

// UploadToken is the temporary AWS access that Scriptoria gives for uploading support data.
type UploadToken struct {
	AccessKeyID     string    `json:"AccessKeyId"`
	SecretAccessKey string    `json:"SecretAccessKey"`
	SessionToken    string    `json:"SessionToken"`
	Expiration      time.Time `json:"Expiration"`
	Region          string    `json:"Region"`
	// URL is the s3://bucket/folder that the token can upload to.
	URL string `json:"Url"`
}

func (t *UploadToken) validate() error {
	if t.AccessKeyID == "" || t.SecretAccessKey == "" || t.SessionToken == "" || !strings.HasPrefix(t.URL, "s3://") {
		return errors.New("the support system sent an incomplete upload token")
	}
	if !t.Expiration.After(time.Now()) {
		return errors.New("the support system sent an expired upload token")
	}
	return nil
}

// UploadService gets access to upload support data to the support system.
type UploadService struct {
	mu sync.Mutex
	// token is kept here for the upload, so the credentials never reach the frontend.
	token *UploadToken
	gen   int
}

func isLoopback(u *url.URL) bool {
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// GetUploadAccess asks Scriptoria for a token to upload to the support request
// that uploadURL links to, e.g. https://app.scriptoria.io/support-data/<id>.
func (s *UploadService) GetUploadAccess(uploadURL string) error {
	s.mu.Lock()
	s.gen++
	gen := s.gen
	s.token = nil
	s.mu.Unlock()

	u, err := url.Parse(strings.TrimSpace(uploadURL))
	if err != nil {
		return accessError(ErrInvalidURL, err)
	}
	secure := u.Scheme == "https" || (u.Scheme == "http" && isLoopback(u))
	id, ok := strings.CutPrefix(u.Path, "/support-data/")
	if !secure || u.Host == "" || !ok || id == "" || strings.Contains(id, "/") {
		return accessError(ErrInvalidURL, fmt.Errorf("%q is not a valid upload location", uploadURL))
	}
	tokenURL := u.Scheme + "://" + u.Host + "/support-data/" + url.PathEscape(id) + "/token"

	req, err := http.NewRequest(http.MethodPost, tokenURL, nil)
	if err != nil {
		return accessError(ErrInvalidURL, err)
	}
	req.Header.Set("Use", "Upload")

	res, err := httpClient.Do(req)
	if err != nil {
		return accessError(ErrUnreachable, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return accessError(ErrAccessDenied, fmt.Errorf("token request returned %s", res.Status))
	}

	var token UploadToken
	if err := json.NewDecoder(res.Body).Decode(&token); err != nil {
		return accessError(ErrInvalidToken, err)
	}
	if err := token.validate(); err != nil {
		return accessError(ErrInvalidToken, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen {
		return accessError(ErrReplaced, errors.New("a newer upload access request replaced this one"))
	}
	s.token = &token
	return nil
}

// UploadSupportData zips the support files of the project in folder and uploads the zip
// to the S3 location given by the token from GetUploadAccess. Files that do not exist
// are left out of the zip; an error is returned if no files at all are found.
func (s *UploadService) UploadSupportData(folder string) error {
	return s.uploadSupportData(folder, "")
}

// uploadSupportData does the work of UploadSupportData. endpoint overrides the S3 endpoint for tests.
func (s *UploadService) uploadSupportData(folder, endpoint string) error {
	s.mu.Lock()
	token := s.token
	s.mu.Unlock()
	if token == nil {
		return errors.New("access to upload has not been granted")
	}
	if time.Now().After(token.Expiration) {
		return errors.New("access to upload has expired; get access again")
	}

	projectName, files, err := findSupportFiles(folder)
	if err != nil {
		return err
	}

	zipFile, err := os.CreateTemp("", "support-data-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(zipFile.Name())
	defer zipFile.Close()

	if err := writeSupportZip(zipFile, folder, files); err != nil {
		return err
	}
	if _, err := zipFile.Seek(0, io.SeekStart); err != nil {
		return err
	}

	bucket, prefix, err := parseUploadLocation(token.URL)
	if err != nil {
		return err
	}
	name := fmt.Sprintf("%s-%s.zip", projectName, time.Now().UTC().Format("20060102-150405"))
	ctx, cancel := context.WithTimeout(context.Background(), uploadTimeout)
	defer cancel()

	return uploadToS3(ctx, token, endpoint, bucket, path.Join(prefix, name), zipFile)
}

// findSupportFiles returns the project name and the paths, relative to folder, of the
// support files that exist. The .appDef file is always first.
func findSupportFiles(folder string) (string, []string, error) {
	appDefs, err := filepath.Glob(filepath.Join(folder, "*.appDef"))
	if err != nil {
		return "", nil, err
	}
	if len(appDefs) == 0 {
		return "", nil, errors.New("no .appDef file found in " + folder)
	}
	appDef := filepath.Base(appDefs[0])
	files := []string{appDef}

	for _, rel := range supportFiles {
		info, err := os.Stat(filepath.Join(folder, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		if info.Mode().IsRegular() {
			files = append(files, rel)
		}
	}
	return strings.TrimSuffix(appDef, filepath.Ext(appDef)), files, nil
}

// writeSupportZip writes the files, given relative to folder, into a zip archive on w.
func writeSupportZip(w io.Writer, folder string, files []string) error {
	zw := zip.NewWriter(w)
	for _, rel := range files {
		if err := addZipFile(zw, filepath.Join(folder, filepath.FromSlash(rel)), rel); err != nil {
			zw.Close()
			return err
		}
	}
	return zw.Close()
}

func addZipFile(zw *zip.Writer, fullPath, name string) error {
	src, err := os.Open(fullPath)
	if err != nil {
		return err
	}
	defer src.Close()

	info, err := src.Stat()
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = filepath.ToSlash(name)
	header.Method = zip.Deflate

	dst, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return err
}

// parseUploadLocation splits an s3://bucket/folder URL into the bucket and the folder key prefix.
func parseUploadLocation(raw string) (bucket, prefix string, err error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "s3" || u.Host == "" {
		return "", "", fmt.Errorf("the support system sent an invalid upload location %q", raw)
	}
	return u.Host, strings.Trim(u.Path, "/"), nil
}

// uploadToS3 uploads body to bucket/key using the token's temporary credentials.
// endpoint overrides the S3 endpoint and is empty except in tests.
func uploadToS3(ctx context.Context, token *UploadToken, endpoint, bucket, key string, body io.Reader) error {
	client := s3.New(s3.Options{
		Region: token.Region,
		Credentials: credentials.NewStaticCredentialsProvider(
			token.AccessKeyID, token.SecretAccessKey, token.SessionToken),
		UsePathStyle:               endpoint != "",
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		BaseEndpoint:               optionalString(endpoint),
	})
	uploader := manager.NewUploader(client)

	_, err := uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   body,
	})
	if err != nil {
		return fmt.Errorf("could not upload the support data: %w", err)
	}
	return nil
}

// optionalString returns nil for an empty string, so the SDK keeps its default value.
func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return aws.String(s)
}
