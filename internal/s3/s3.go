// Package s3 uploads chart packages to the App Store's S3 store, where the App Store reads a
// version's package from <workspace>/<version ID> (the console's controller manager,
// helmrelease/get_chart_data.go). It takes the place of openpitrix-jobs' pkg/s3, which used
// aws-sdk-go v1, now out of support.
package s3

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/petasus-ai/kaas-app-catalog/internal/config"
)

// Uploader puts an object in the store.
type Uploader interface {
	// Upload writes body at key, to be downloaded as fileName.
	Upload(ctx context.Context, key, fileName string, body []byte) error
}

// Client is the store's bucket.
type Client struct {
	s3     *s3.Client
	bucket string
}

// New connects to the store and checks that its bucket is there: the store makes it when it
// starts (the console's chart, appstore.yaml).
func New(ctx context.Context, opts *config.S3) (*Client, error) {
	scheme := "https://"
	if opts.DisableSSL {
		scheme = "http://"
	}
	endpoint := opts.Endpoint
	if !hasScheme(endpoint) {
		endpoint = scheme + endpoint
	}
	client := s3.New(s3.Options{
		Region:       opts.Region,
		BaseEndpoint: aws.String(endpoint),
		UsePathStyle: opts.ForcePathStyle,
		Credentials:  credentials.NewStaticCredentialsProvider(opts.AccessKeyID, opts.SecretAccessKey, opts.SessionToken),
		// SeaweedFS, like other S3 servers that are not AWS, may refuse the CRC checksums the
		// SDK sends by default since 2025. Send and check them only where S3 requires them.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})
	if _, err := client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(opts.Bucket)}); err != nil {
		return nil, fmt.Errorf("the bucket %s of %s: %w", opts.Bucket, opts.Endpoint, err)
	}
	return &Client{s3: client, bucket: opts.Bucket}, nil
}

// Upload implements Uploader.
func (c *Client) Upload(ctx context.Context, key, fileName string, body []byte) error {
	_, err := c.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:             aws.String(c.bucket),
		Key:                aws.String(key),
		Body:               bytes.NewReader(body),
		ContentLength:      aws.Int64(int64(len(body))),
		ContentDisposition: aws.String(fmt.Sprintf("attachment; filename=\"%s\"", fileName)),
	})
	return err
}

func hasScheme(endpoint string) bool {
	return strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://")
}
