package s3

import (
	"context"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"github.com/petasus-ai/kaas-app-catalog/internal/config"
)

// fakeStore is an S3 server in memory with the bucket app-store, as the KaaS store has it.
func fakeStore(t *testing.T) *config.S3 {
	t.Helper()
	backend := s3mem.New()
	if err := backend.CreateBucket("app-store"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(gofakes3.New(backend).Server())
	t.Cleanup(server.Close)
	return &config.S3{
		Endpoint: server.URL, Region: "us-east-1", DisableSSL: true, ForcePathStyle: true,
		AccessKeyID: "AKIA0000000000000000", SecretAccessKey: "s3cr3t", Bucket: "app-store",
	}
}

func TestUploadPutsThePackageAtItsKey(t *testing.T) {
	ctx := context.Background()
	opts := fakeStore(t)
	client, err := New(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Upload(ctx, "system-workspace/appv-1", "appv-1", []byte("chart")); err != nil {
		t.Fatal(err)
	}
	out, err := client.s3.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String("app-store"), Key: aws.String("system-workspace/appv-1")})
	if err != nil {
		t.Fatal(err)
	}
	defer out.Body.Close()
	body, _ := io.ReadAll(out.Body)
	if string(body) != "chart" {
		t.Fatalf("body = %q", body)
	}
	if got := aws.ToString(out.ContentDisposition); got != `attachment; filename="appv-1"` {
		t.Fatalf("content disposition = %q", got)
	}
}

func TestNewFailsWithoutTheBucket(t *testing.T) {
	opts := fakeStore(t)
	opts.Bucket = "missing"
	if _, err := New(context.Background(), opts); err == nil {
		t.Fatal("New succeeded without the bucket")
	}
}

func TestNewTakesAnEndpointWithoutAScheme(t *testing.T) {
	opts := fakeStore(t)
	opts.Endpoint = opts.Endpoint[len("http://"):]
	if _, err := New(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
}
