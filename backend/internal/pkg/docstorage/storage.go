// Package docstorage stores private file bodies. Callers authorize reads using
// the owning record and persist the returned driver alongside the immutable key.
package docstorage

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
)

const maxBytes = 25 << 20

type ossConfig struct {
	region, bucket, id, secret, endpoint, token string
}

func settings() (ossConfig, error) {
	get := func(key string) string { return strings.TrimSpace(os.Getenv("DEVHUB_OSS_" + key)) }
	cfg := ossConfig{get("REGION"), get("BUCKET"), get("ACCESS_KEY_ID"), get("ACCESS_KEY_SECRET"), get("ENDPOINT"), get("SECURITY_TOKEN")}
	if cfg != (ossConfig{}) && (cfg.region == "" || cfg.bucket == "" || cfg.id == "" || cfg.secret == "") {
		return cfg, errors.New("OSS 配置不完整，请检查区域、存储桶及访问密钥")
	}
	return cfg, nil
}

// Driver selects the destination of new uploads, never the source of existing ones.
func Driver() (string, error) {
	cfg, err := settings()
	if err != nil {
		return "", err
	}
	if cfg.bucket == "" {
		return "local", nil
	}
	return "oss", nil
}

// Reuse the SDK connection pool across requests without pinning old credentials.
var shared struct {
	sync.Mutex
	config ossConfig
	client *oss.Client
}

func (cfg ossConfig) client() *oss.Client {
	shared.Lock()
	defer shared.Unlock()
	if shared.client == nil || shared.config != cfg {
		options := oss.NewConfig().WithRegion(cfg.region).
			WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.id, cfg.secret, cfg.token)).
			WithConnectTimeout(5 * time.Second).WithReadWriteTimeout(30 * time.Second)
		if cfg.endpoint != "" {
			options.WithEndpoint(cfg.endpoint)
		}
		shared.config, shared.client = cfg, oss.NewClient(options)
	}
	return shared.client
}

func localDir() string {
	if dir := strings.TrimSpace(os.Getenv("DEVHUB_DOC_ASSETS_DIR")); dir != "" {
		return dir
	}
	return "./data/doc-assets"
}

func putLocal(key string, content []byte) error {
	dir := localDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(path.Dir(key), 0700); err != nil {
		return err
	}
	// Publish only the fully written inode, never truncate a concurrent upload.
	tmp := ".upload-" + rand.Text()
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = f.Write(content)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Link(tmp, key)
}

func validKey(key string) bool {
	return key != "." && fs.ValidPath(key) && !strings.ContainsAny(key, "\\\x00")
}

// Put accepts server-generated, immutable keys, not client filenames. A retry
// after a failed DB commit may find a complete object from the prior request.
func Put(ctx context.Context, key string, content []byte, mimeType string) (string, error) {
	if !validKey(key) || len(content) > maxBytes {
		return "", fs.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	cfg, err := settings()
	if err != nil {
		return "", err
	}
	driver := "local"
	if cfg.bucket == "" {
		err = putLocal(key, content)
	} else {
		driver = "oss"
		_, err = cfg.client().PutObject(ctx, &oss.PutObjectRequest{
			Bucket: &cfg.bucket, Key: &key, ContentType: &mimeType, Body: bytes.NewReader(content),
			Acl: oss.ObjectACLPrivate, ForbidOverwrite: oss.Ptr("true"),
		})
		var service *oss.ServiceError
		if errors.As(err, &service) && service.Code == "FileAlreadyExists" {
			err = fs.ErrExist
		}
	}
	if errors.Is(err, fs.ErrExist) {
		previous, readErr := Read(ctx, driver, key)
		if readErr != nil {
			return "", readErr
		}
		if bytes.Equal(previous, content) {
			return driver, nil
		}
	}
	if err != nil {
		return "", err
	}
	return driver, nil
}

func Read(ctx context.Context, driver, key string) ([]byte, error) {
	if !validKey(key) {
		return nil, fs.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var body io.ReadCloser
	var size int64
	switch driver {
	case "local":
		file, err := os.OpenInRoot(localDir(), key)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		st, err := file.Stat()
		if err != nil {
			return nil, err
		}
		body, size = file, st.Size()
	case "oss":
		cfg, err := settings()
		if err != nil || cfg.bucket == "" {
			return nil, errors.New("读取该资源需要原 OSS 配置")
		}
		result, err := cfg.client().GetObject(ctx, &oss.GetObjectRequest{Bucket: &cfg.bucket, Key: &key})
		if err != nil {
			return nil, err
		}
		defer result.Body.Close()
		body, size = result.Body, result.ContentLength
	default:
		return nil, errors.New("未知的资源存储方式")
	}
	if size > maxBytes {
		return nil, errors.New("资源超过 25 MiB")
	}
	if size > 0 {
		data := make([]byte, size)
		_, err := io.ReadFull(body, data)
		return data, err
	}
	data, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if len(data) > maxBytes {
		return nil, errors.New("资源超过 25 MiB")
	}
	return data, err
}
