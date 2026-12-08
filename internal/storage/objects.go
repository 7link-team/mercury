package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Objects struct {
	client *minio.Client
	bucket string
}

func OpenObjects(endpoint, bucket, region, accessKey, secretKey, sessionToken string) (*Objects, error) {
	address, err := url.Parse(endpoint)
	if err != nil || address.Host == "" || address.User != nil ||
		(address.Scheme != "http" && address.Scheme != "https") ||
		(address.Path != "" && address.Path != "/") || address.ForceQuery || address.RawQuery != "" || address.Fragment != "" {
		return nil, errors.New("attachment endpoint must be an HTTP or HTTPS origin")
	}
	if bucket == "" || accessKey == "" || secretKey == "" {
		return nil, errors.New("attachment bucket and S3 credentials are required")
	}
	client, err := minio.New(address.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(accessKey, secretKey, sessionToken),
		Secure:       address.Scheme == "https",
		Region:       region,
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		return nil, err
	}
	return &Objects{client: client, bucket: bucket}, nil
}

func (s *Objects) Probe(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err == nil && !exists {
		return errors.New("attachment bucket unavailable")
	}
	return err
}

func (s *Objects) Put(ctx context.Context, id string, content []byte) error {
	_, err := s.client.PutObject(ctx, s.bucket, "attachments/"+id, bytes.NewReader(content), int64(len(content)),
		minio.PutObjectOptions{ContentType: "application/octet-stream", DisableMultipart: true})
	return err
}

func (s *Objects) Open(ctx context.Context, id string, expectedSize int) (io.ReadCloser, error) {
	body, err := s.client.GetObject(ctx, s.bucket, "attachments/"+id, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	info, err := body.Stat()
	if err != nil {
		body.Close()
		return nil, err
	}
	if info.Size != int64(expectedSize) {
		body.Close()
		return nil, errors.New("stored attachment has an unexpected size")
	}
	return body, nil
}

func (s *Objects) Delete(ctx context.Context, id string) error {
	return s.client.RemoveObject(ctx, s.bucket, "attachments/"+id, minio.RemoveObjectOptions{})
}
