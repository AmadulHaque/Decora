package backups

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/zalando/go-keyring"

	"decora/internal/apperr"
)

const (
	DestinationServer      = "server"
	DestinationLocal       = "local"
	DestinationBoth        = "both"
	DestinationS3          = "s3"
	DestinationGoogleDrive = "google_drive"

	DestinationKeychainService = "decora.backups.destinations"
)

type SecretStore interface {
	Set(service, account, secret string) error
	Get(service, account string) (string, error)
	Delete(service, account string) error
}

type keyringStore struct{}

func (keyringStore) Set(service, account, secret string) error {
	return keyring.Set(service, account, secret)
}
func (keyringStore) Get(service, account string) (string, error) {
	return keyring.Get(service, account)
}
func (keyringStore) Delete(service, account string) error {
	return keyring.Delete(service, account)
}

func destinationAccount(jobID, kind string) string {
	return "job:" + jobID + ":" + kind
}

func (s *Service) saveS3Credentials(jobID, accessKeyID, secretAccessKey string) error {
	if s.secrets == nil {
		return apperr.New("backup_credentials_unavailable", "secure storage is unavailable")
	}
	if err := s.secrets.Set(DestinationKeychainService, destinationAccount(jobID, "s3_access_key_id"), accessKeyID); err != nil {
		return apperr.New("backup_credentials_store_failed", "could not store the S3 credentials in the OS keychain")
	}
	if err := s.secrets.Set(DestinationKeychainService, destinationAccount(jobID, "s3_secret_access_key"), secretAccessKey); err != nil {
		return apperr.New("backup_credentials_store_failed", "could not store the S3 credentials in the OS keychain")
	}
	return nil
}

func (s *Service) s3Credentials(jobID string) (string, string, error) {
	if s.secrets == nil {
		return "", "", apperr.New("backup_credentials_missing", "secure storage is unavailable")
	}
	accessKeyID, err := s.secrets.Get(DestinationKeychainService, destinationAccount(jobID, "s3_access_key_id"))
	if err != nil || strings.TrimSpace(accessKeyID) == "" {
		return "", "", apperr.New("backup_credentials_missing", "enter the S3 access key ID and secret access key")
	}
	secretAccessKey, err := s.secrets.Get(DestinationKeychainService, destinationAccount(jobID, "s3_secret_access_key"))
	if err != nil || strings.TrimSpace(secretAccessKey) == "" {
		return "", "", apperr.New("backup_credentials_missing", "enter the S3 access key ID and secret access key")
	}
	return accessKeyID, secretAccessKey, nil
}

func validateGoogleServiceAccount(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("enter the Google service account JSON")
	}
	var payload struct {
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return errors.New("the Google service account JSON is not valid")
	}
	if strings.TrimSpace(payload.ClientEmail) == "" || strings.TrimSpace(payload.PrivateKey) == "" {
		return errors.New("the Google service account JSON needs client_email and private_key")
	}
	if _, err := parseRSAPrivateKey(payload.PrivateKey); err != nil {
		return errors.New("the Google service account private_key could not be read")
	}
	return nil
}

func (s *Service) saveGoogleCredentials(jobID, raw string) error {
	if s.secrets == nil {
		return apperr.New("backup_credentials_unavailable", "secure storage is unavailable")
	}
	if err := s.secrets.Set(DestinationKeychainService, destinationAccount(jobID, "gdrive_service_account"), strings.TrimSpace(raw)); err != nil {
		return apperr.New("backup_credentials_store_failed", "could not store the Google service account in the OS keychain")
	}
	return nil
}

func (s *Service) googleCredentials(jobID string) (string, error) {
	if s.secrets == nil {
		return "", apperr.New("backup_credentials_missing", "secure storage is unavailable")
	}
	raw, err := s.secrets.Get(DestinationKeychainService, destinationAccount(jobID, "gdrive_service_account"))
	if err != nil || strings.TrimSpace(raw) == "" {
		return "", apperr.New("backup_credentials_missing", "enter the Google service account JSON")
	}
	return raw, nil
}

func (s *Service) googleServiceAccount(jobID string) (string, *rsa.PrivateKey, error) {
	raw, err := s.googleCredentials(jobID)
	if err != nil {
		return "", nil, err
	}
	var payload struct {
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return "", nil, apperr.New("backup_credentials_invalid", "the Google service account JSON is not valid")
	}
	key, err := parseRSAPrivateKey(payload.PrivateKey)
	if err != nil {
		return "", nil, apperr.New("backup_credentials_invalid", "the Google service account private_key could not be read")
	}
	return strings.TrimSpace(payload.ClientEmail), key, nil
}

func parseRSAPrivateKey(raw string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return nil, errors.New("private key is not PEM")
	}
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if key, ok := parsed.(*rsa.PrivateKey); ok {
			return key, nil
		}
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, errors.New("unsupported private key")
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write(data)
	return h.Sum(nil)
}

func escapeKeyPath(key string) string {
	segments := strings.Split(strings.TrimLeft(key, "/"), "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}

// uploadS3 uploads a finished backup file to an S3-compatible bucket using
// owner-entered endpoint/bucket metadata and keychain-stored credentials.
func (s *Service) uploadS3(ctx context.Context, job Job, localPath, fileName string) (string, error) {
	accessKeyID, secretAccessKey, err := s.s3Credentials(job.ID)
	if err != nil {
		return "", err
	}
	rawEndpoint := strings.TrimRight(strings.TrimSpace(job.S3Endpoint), "/")
	if rawEndpoint == "" {
		return "", apperr.New("backup_s3_endpoint_invalid", "enter the S3 endpoint URL")
	}
	if !strings.HasPrefix(rawEndpoint, "http://") && !strings.HasPrefix(rawEndpoint, "https://") {
		rawEndpoint = "https://" + rawEndpoint
	}
	parsed, err := url.Parse(rawEndpoint)
	if err != nil || parsed.Host == "" {
		return "", apperr.New("backup_s3_endpoint_invalid", "enter a valid S3 endpoint URL")
	}
	bucket := strings.TrimSpace(job.S3Bucket)
	region := strings.TrimSpace(job.S3Region)
	if region == "" {
		region = "us-east-1"
	}
	prefix := strings.Trim(strings.TrimSpace(job.S3Prefix), "/")
	key := fileName
	if prefix != "" {
		key = prefix + "/" + fileName
	}
	canonicalURI := strings.TrimRight(parsed.EscapedPath(), "/") + "/" + url.PathEscape(bucket) + "/" + escapeKeyPath(key)

	file, err := os.Open(localPath)
	if err != nil {
		return "", apperr.New("backup_s3_failed", "could not open the backup file for S3 upload")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", apperr.New("backup_s3_failed", "could not read the backup file for S3 upload")
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", apperr.New("backup_s3_failed", "could not read the backup file for S3 upload")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", apperr.New("backup_s3_failed", "could not read the backup file for S3 upload")
	}
	payloadHash := hex.EncodeToString(hasher.Sum(nil))
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := dateStamp + "/" + region + "/s3/aws4_request"
	canonicalHeaders := "host:" + parsed.Host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := "PUT\n" + canonicalURI + "\n\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + payloadHash
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))
	signingKey := hmacSHA256([]byte("AWS4"+secretAccessKey), []byte(dateStamp))
	signingKey = hmacSHA256(signingKey, []byte(region))
	signingKey = hmacSHA256(signingKey, []byte("s3"))
	signingKey = hmacSHA256(signingKey, []byte("aws4_request"))
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))
	authorization := "AWS4-HMAC-SHA256 Credential=" + accessKeyID + "/" + scope +
		", SignedHeaders=" + signedHeaders + ", Signature=" + signature

	target := parsed.Scheme + "://" + parsed.Host + canonicalURI
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, target, file)
	if err != nil {
		return "", apperr.New("backup_s3_failed", "could not prepare the S3 upload")
	}
	request.ContentLength = info.Size()
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("X-Amz-Date", amzDate)
	request.Header.Set("X-Amz-Content-Sha256", payloadHash)
	request.Header.Set("Authorization", authorization)
	client := s.cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", apperr.New("backup_s3_failed", "could not upload the backup to S3")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		detail := strings.TrimSpace(string(body))
		if detail != "" {
			return "", apperr.New("backup_s3_failed", fmt.Sprintf("S3 upload failed (%d): %s", response.StatusCode, detail))
		}
		return "", apperr.New("backup_s3_failed", fmt.Sprintf("S3 upload failed (%d)", response.StatusCode))
	}
	return "s3://" + bucket + "/" + path.Join(key), nil
}

// uploadGoogleDrive uploads a finished backup file to the configured Drive
// folder using the owner's keychain-stored service account.
func (s *Service) uploadGoogleDrive(ctx context.Context, job Job, localPath, fileName string) (string, error) {
	email, key, err := s.googleServiceAccount(job.ID)
	if err != nil {
		return "", err
	}
	folderID := strings.TrimSpace(job.GDriveFolderID)
	if folderID == "" {
		return "", apperr.New("backup_gdrive_folder_required", "enter the Google Drive folder ID")
	}
	client := s.cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	tokenURL := s.cfg.GoogleTokenURL
	if tokenURL == "" {
		tokenURL = DefaultGoogleTokenURL
	}
	driveURL := s.cfg.GoogleDriveBaseURL
	if driveURL == "" {
		driveURL = DefaultGoogleDriveBaseURL
	}
	now := s.now().UTC()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{
		"iss":   email,
		"scope": "https://www.googleapis.com/auth/drive.file",
		"aud":   tokenURL,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	unsigned := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", apperr.New("backup_gdrive_failed", "could not sign the Google service account token")
	}
	assertion := unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)
	tokenRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", apperr.New("backup_gdrive_failed", "could not prepare the Google token request")
	}
	tokenRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenResponse, err := client.Do(tokenRequest)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", apperr.New("backup_gdrive_failed", "could not reach Google for the Drive upload")
	}
	defer tokenResponse.Body.Close()
	tokenBody, _ := io.ReadAll(io.LimitReader(tokenResponse.Body, 1<<20))
	if tokenResponse.StatusCode < 200 || tokenResponse.StatusCode >= 300 {
		return "", apperr.New("backup_gdrive_failed", "Google rejected the service account credentials")
	}
	var tokenPayload struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(tokenBody, &tokenPayload); err != nil || tokenPayload.AccessToken == "" {
		return "", apperr.New("backup_gdrive_failed", "Google did not return an access token")
	}

	file, err := os.Open(localPath)
	if err != nil {
		return "", apperr.New("backup_gdrive_failed", "could not open the backup file for Google Drive")
	}
	defer file.Close()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	metadata, _ := json.Marshal(map[string]any{
		"name":    fileName,
		"parents": []string{folderID},
	})
	metaHeader := make(textproto.MIMEHeader)
	metaHeader.Set("Content-Type", "application/json; charset=UTF-8")
	metaPart, _ := writer.CreatePart(metaHeader)
	_, _ = metaPart.Write(metadata)
	mediaHeader := make(textproto.MIMEHeader)
	mediaHeader.Set("Content-Type", "application/octet-stream")
	mediaPart, _ := writer.CreatePart(mediaHeader)
	if _, err := io.Copy(mediaPart, file); err != nil {
		return "", apperr.New("backup_gdrive_failed", "could not read the backup file for Google Drive")
	}
	_ = writer.Close()

	uploadURL := strings.TrimRight(driveURL, "/") + "/upload/drive/v3/files?uploadType=multipart&fields=id,webViewLink"
	uploadRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, &body)
	if err != nil {
		return "", apperr.New("backup_gdrive_failed", "could not prepare the Google Drive upload")
	}
	uploadRequest.Header.Set("Content-Type", writer.FormDataContentType())
	uploadRequest.Header.Set("Authorization", "Bearer "+tokenPayload.AccessToken)
	response, err := client.Do(uploadRequest)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", apperr.New("backup_gdrive_failed", "could not upload the backup to Google Drive")
	}
	defer response.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", apperr.New("backup_gdrive_failed", fmt.Sprintf("Google Drive upload failed (%d)", response.StatusCode))
	}
	var uploaded struct {
		ID          string `json:"id"`
		WebViewLink string `json:"webViewLink"`
	}
	if err := json.Unmarshal(responseBody, &uploaded); err != nil || uploaded.ID == "" {
		return "", apperr.New("backup_gdrive_failed", "Google Drive did not return the uploaded file")
	}
	if uploaded.WebViewLink != "" {
		return uploaded.WebViewLink, nil
	}
	return "gdrive://" + uploaded.ID, nil
}

func (s *Service) deleteDestinationObject(ctx context.Context, job Job, destination, detail string) error {
	switch destination {
	case DestinationS3:
		return s.deleteS3Object(ctx, job, detail)
	case DestinationGoogleDrive:
		return s.deleteGoogleDriveFile(ctx, job, detail)
	default:
		return nil
	}
}

func (s *Service) deleteS3Object(ctx context.Context, job Job, detail string) error {
	if !strings.HasPrefix(detail, "s3://") {
		return errors.New("the S3 backup location is not valid")
	}
	raw := strings.TrimPrefix(detail, "s3://")
	slash := strings.Index(raw, "/")
	if slash <= 0 || slash == len(raw)-1 {
		return errors.New("the S3 backup location is not valid")
	}
	bucket := raw[:slash]
	key := raw[slash+1:]
	accessKeyID, secretAccessKey, err := s.s3Credentials(job.ID)
	if err != nil {
		return err
	}
	rawEndpoint := strings.TrimRight(strings.TrimSpace(job.S3Endpoint), "/")
	if rawEndpoint == "" {
		return errors.New("the S3 endpoint is missing")
	}
	if !strings.HasPrefix(rawEndpoint, "http://") && !strings.HasPrefix(rawEndpoint, "https://") {
		rawEndpoint = "https://" + rawEndpoint
	}
	parsed, err := url.Parse(rawEndpoint)
	if err != nil || parsed.Host == "" {
		return errors.New("the S3 endpoint is not valid")
	}
	region := strings.TrimSpace(job.S3Region)
	if region == "" {
		region = "us-east-1"
	}
	canonicalURI := strings.TrimRight(parsed.EscapedPath(), "/") + "/" + url.PathEscape(bucket) + "/" + escapeKeyPath(key)
	payloadHash := sha256Hex(nil)
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := dateStamp + "/" + region + "/s3/aws4_request"
	canonicalHeaders := "host:" + parsed.Host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := "DELETE\n" + canonicalURI + "\n\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + payloadHash
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))
	signingKey := hmacSHA256([]byte("AWS4"+secretAccessKey), []byte(dateStamp))
	signingKey = hmacSHA256(signingKey, []byte(region))
	signingKey = hmacSHA256(signingKey, []byte("s3"))
	signingKey = hmacSHA256(signingKey, []byte("aws4_request"))
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))
	authorization := "AWS4-HMAC-SHA256 Credential=" + accessKeyID + "/" + scope +
		", SignedHeaders=" + signedHeaders + ", Signature=" + signature
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, parsed.Scheme+"://"+parsed.Host+canonicalURI, nil)
	if err != nil {
		return errors.New("could not prepare the S3 delete")
	}
	request.Header.Set("X-Amz-Date", amzDate)
	request.Header.Set("X-Amz-Content-Sha256", payloadHash)
	request.Header.Set("Authorization", authorization)
	client := s.cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("could not reach S3 to delete the backup")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusNoContent {
		return nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("S3 delete failed (%d)", response.StatusCode)
	}
	return nil
}

func (s *Service) googleDriveAccess(ctx context.Context, job Job) (*http.Client, string, string, error) {
	email, key, err := s.googleServiceAccount(job.ID)
	if err != nil {
		return nil, "", "", err
	}
	client := s.cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	tokenURL := s.cfg.GoogleTokenURL
	if tokenURL == "" {
		tokenURL = DefaultGoogleTokenURL
	}
	driveURL := s.cfg.GoogleDriveBaseURL
	if driveURL == "" {
		driveURL = DefaultGoogleDriveBaseURL
	}
	now := s.now().UTC()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{
		"iss":   email,
		"scope": "https://www.googleapis.com/auth/drive.file",
		"aud":   tokenURL,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	unsigned := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, "", "", errors.New("could not sign the Google service account token")
	}
	assertion := unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, "", "", errors.New("could not prepare the Google token request")
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", "", ctx.Err()
		}
		return nil, "", "", errors.New("could not reach Google for the Drive request")
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, "", "", errors.New("Google rejected the service account credentials")
	}
	var payload struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.AccessToken == "" {
		return nil, "", "", errors.New("Google did not return an access token")
	}
	return client, payload.AccessToken, driveURL, nil
}

func (s *Service) deleteGoogleDriveFile(ctx context.Context, job Job, detail string) error {
	fileID := strings.TrimSpace(detail)
	if strings.HasPrefix(fileID, "gdrive://") {
		fileID = strings.TrimPrefix(fileID, "gdrive://")
	} else if index := strings.Index(fileID, "/file/d/"); index >= 0 {
		fileID = fileID[index+len("/file/d/"):]
		if slash := strings.IndexAny(fileID, "/?"); slash >= 0 {
			fileID = fileID[:slash]
		}
	}
	if fileID == "" {
		return errors.New("the Google Drive file id is not valid")
	}
	client, token, driveURL, err := s.googleDriveAccess(ctx, job)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		strings.TrimRight(driveURL, "/")+"/drive/v3/files/"+url.PathEscape(fileID), nil)
	if err != nil {
		return errors.New("could not prepare the Google Drive delete")
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("could not reach Google Drive to delete the backup")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusNoContent {
		return nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("Google Drive delete failed (%d)", response.StatusCode)
	}
	return nil
}

func googleDriveFileID(detail string) string {
	fileID := strings.TrimSpace(detail)
	if strings.HasPrefix(fileID, "gdrive://") {
		return strings.TrimPrefix(fileID, "gdrive://")
	}
	if index := strings.Index(fileID, "/file/d/"); index >= 0 {
		fileID = fileID[index+len("/file/d/"):]
		if slash := strings.IndexAny(fileID, "/?"); slash >= 0 {
			fileID = fileID[:slash]
		}
	}
	return fileID
}

func (s *Service) signedS3Request(ctx context.Context, job Job, method, detail string, body io.Reader, size int64) (*http.Request, string, error) {
	if !strings.HasPrefix(detail, "s3://") {
		return nil, "", errors.New("the S3 backup location is not valid")
	}
	raw := strings.TrimPrefix(detail, "s3://")
	slash := strings.Index(raw, "/")
	if slash <= 0 || slash == len(raw)-1 {
		return nil, "", errors.New("the S3 backup location is not valid")
	}
	bucket := raw[:slash]
	key := raw[slash+1:]
	accessKeyID, secretAccessKey, err := s.s3Credentials(job.ID)
	if err != nil {
		return nil, "", err
	}
	rawEndpoint := strings.TrimRight(strings.TrimSpace(job.S3Endpoint), "/")
	if rawEndpoint == "" {
		return nil, "", errors.New("the S3 endpoint is missing")
	}
	if !strings.HasPrefix(rawEndpoint, "http://") && !strings.HasPrefix(rawEndpoint, "https://") {
		rawEndpoint = "https://" + rawEndpoint
	}
	parsed, err := url.Parse(rawEndpoint)
	if err != nil || parsed.Host == "" {
		return nil, "", errors.New("the S3 endpoint is not valid")
	}
	region := strings.TrimSpace(job.S3Region)
	if region == "" {
		region = "us-east-1"
	}
	canonicalURI := strings.TrimRight(parsed.EscapedPath(), "/") + "/" + url.PathEscape(bucket) + "/" + escapeKeyPath(key)
	payloadHash := sha256Hex(nil)
	if body != nil {
		hasher := sha256.New()
		data, err := io.ReadAll(body)
		if err != nil {
			return nil, "", err
		}
		_, _ = hasher.Write(data)
		payloadHash = hex.EncodeToString(hasher.Sum(nil))
		body = bytes.NewReader(data)
		size = int64(len(data))
	}
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := dateStamp + "/" + region + "/s3/aws4_request"
	canonicalHeaders := "host:" + parsed.Host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := method + "\n" + canonicalURI + "\n\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + payloadHash
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))
	signingKey := hmacSHA256([]byte("AWS4"+secretAccessKey), []byte(dateStamp))
	signingKey = hmacSHA256(signingKey, []byte(region))
	signingKey = hmacSHA256(signingKey, []byte("s3"))
	signingKey = hmacSHA256(signingKey, []byte("aws4_request"))
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))
	authorization := "AWS4-HMAC-SHA256 Credential=" + accessKeyID + "/" + scope +
		", SignedHeaders=" + signedHeaders + ", Signature=" + signature
	request, err := http.NewRequestWithContext(ctx, method, parsed.Scheme+"://"+parsed.Host+canonicalURI, body)
	if err != nil {
		return nil, "", errors.New("could not prepare the S3 request")
	}
	if size > 0 {
		request.ContentLength = size
	}
	request.Header.Set("X-Amz-Date", amzDate)
	request.Header.Set("X-Amz-Content-Sha256", payloadHash)
	request.Header.Set("Authorization", authorization)
	return request, detail, nil
}

func (s *Service) downloadS3Object(ctx context.Context, job Job, detail, dest string) (int64, error) {
	request, _, err := s.signedS3Request(ctx, job, http.MethodGet, detail, nil, 0)
	if err != nil {
		return 0, err
	}
	client := s.cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errors.New("could not reach S3 to download the backup")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return 0, fmt.Errorf("S3 download failed (%d)", response.StatusCode)
	}
	file, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, errors.New("could not create the local backup file")
	}
	written, copyErr := io.Copy(file, response.Body)
	closeErr := file.Close()
	if copyErr != nil {
		return 0, errors.New("could not download the backup from S3")
	}
	if closeErr != nil {
		return 0, closeErr
	}
	return written, nil
}

func (s *Service) downloadGoogleDriveFile(ctx context.Context, job Job, detail, dest string) (int64, error) {
	fileID := googleDriveFileID(detail)
	if fileID == "" {
		return 0, errors.New("the Google Drive file id is not valid")
	}
	client, token, driveURL, err := s.googleDriveAccess(ctx, job)
	if err != nil {
		return 0, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		strings.TrimRight(driveURL, "/")+"/drive/v3/files/"+url.PathEscape(fileID)+"?alt=media", nil)
	if err != nil {
		return 0, errors.New("could not prepare the Google Drive download")
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errors.New("could not reach Google Drive to download the backup")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return 0, fmt.Errorf("Google Drive download failed (%d)", response.StatusCode)
	}
	file, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, errors.New("could not create the local backup file")
	}
	written, copyErr := io.Copy(file, response.Body)
	closeErr := file.Close()
	if copyErr != nil {
		return 0, errors.New("could not download the backup from Google Drive")
	}
	if closeErr != nil {
		return 0, closeErr
	}
	return written, nil
}

// downloadRunCloudToFile downloads a cloud-backed backup run to dest.
func (s *Service) downloadRunCloudToFile(ctx context.Context, run Run, dest string) (int64, error) {
	if run.DestinationDetail == "" || run.JobID == "" {
		return 0, errors.New("this backup has no cloud copy to download")
	}
	job, err := s.GetJob(ctx, run.JobID)
	if err != nil {
		return 0, apperr.New("backup_job_not_found", "the backup job for this run was not found")
	}
	var size int64
	switch run.Destination {
	case DestinationS3:
		size, err = s.downloadS3Object(ctx, job, run.DestinationDetail, dest)
	case DestinationGoogleDrive:
		size, err = s.downloadGoogleDriveFile(ctx, job, run.DestinationDetail, dest)
	default:
		return 0, errors.New("this backup has no cloud copy to download")
	}
	if err != nil {
		return 0, err
	}
	hash, err := localSHA256(dest)
	if err != nil {
		return 0, err
	}
	if run.ChecksumSHA256 != "" && hash != run.ChecksumSHA256 {
		_ = os.Remove(dest)
		return 0, fmt.Errorf("downloaded backup checksum does not match the recorded checksum")
	}
	return size, nil
}

func (s *Service) downloadCloudRun(ctx context.Context, run Run) (Run, error) {
	dir := s.defaultLocalDir(ctx)
	if run.JobID != "" {
		if job, err := s.GetJob(ctx, run.JobID); err == nil && strings.TrimSpace(job.TargetLocalDir) != "" {
			dir = job.TargetLocalDir
		}
	}
	dir, err := expandLocalPath(dir)
	if err != nil {
		return Run{}, fmt.Errorf("local backup folder is not usable: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Run{}, fmt.Errorf("could not create the local backup folder: %w", err)
	}
	name := run.FileName
	if name == "" {
		name = "backup-" + run.ID
	}
	dest := ensureUniqueLocalPath(dir, sanitizeFileName(name))
	temp := dest + ".part"
	defer func() { _ = os.Remove(temp) }()
	s.emitProgress(Progress{
		RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
		Phase: "download", Message: "Downloading " + name,
	})
	if _, err := s.downloadRunCloudToFile(ctx, run, temp); err != nil {
		return Run{}, err
	}
	if err := os.Rename(temp, dest); err != nil {
		return Run{}, fmt.Errorf("could not save the downloaded backup: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE backup_runs SET local_path = ? WHERE id = ?`, dest, run.ID); err != nil {
		return Run{}, err
	}
	updated, err := s.GetRun(ctx, run.ID)
	if err != nil {
		return Run{}, err
	}
	s.emitEventRun(updated)
	return updated, nil
}

func (s *Service) emitEventRun(run Run) {
	if s.eventSink != nil {
		s.eventSink("backups:run", run)
	}
}
