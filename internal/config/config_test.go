package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The ConfigMap's kubesphere.yaml and the Secret's openpitrix.yaml as the console's chart
// writes them.
const configMapYAML = `authentication:
  multipleLogin: true
openpitrix:
  s3:
    endpoint: http://seaweedfs-all-in-one.petasus-system.svc:8333
    region: us-east-1
    disableSSL: true
    forcePathStyle: true
    bucket: "app-store"
monitoring:
  endpoint: http://prometheus
`

const secretYAML = `openpitrix:
  s3:
    accessKeyID: "AKIA0000000000000000"
    secretAccessKey: "s3cr3t"
`

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadS3MergesTheKeysOverTheAddress(t *testing.T) {
	dir := t.TempDir()
	s3, err := LoadS3(write(t, dir, "kubesphere.yaml", configMapYAML), write(t, dir, "openpitrix.yaml", secretYAML))
	if err != nil {
		t.Fatal(err)
	}
	want := S3{
		Endpoint:        "http://seaweedfs-all-in-one.petasus-system.svc:8333",
		Region:          "us-east-1",
		DisableSSL:      true,
		ForcePathStyle:  true,
		AccessKeyID:     "AKIA0000000000000000",
		SecretAccessKey: "s3cr3t",
		Bucket:          "app-store",
	}
	if *s3 != want {
		t.Fatalf("got %+v, want %+v", *s3, want)
	}
	if got := s3.String(); got != "endpoint http://seaweedfs-all-in-one.petasus-system.svc:8333, bucket app-store" {
		t.Fatalf("String() = %q: it must not show the keys", got)
	}
}

func TestLoadS3IsIncompleteUntilTheConsoleWritesEverything(t *testing.T) {
	dir := t.TempDir()
	cases := map[string][2]string{
		"no Secret item": {write(t, dir, "a.yaml", configMapYAML), filepath.Join(dir, "missing.yaml")},
		"no App Store":   {write(t, dir, "b.yaml", "authentication: {}\n"), write(t, dir, "c.yaml", secretYAML)},
		"no keys":        {write(t, dir, "d.yaml", configMapYAML), write(t, dir, "e.yaml", "openpitrix: {s3: {}}\n")},
		"no bucket": {
			write(t, dir, "f.yaml", "openpitrix: {s3: {endpoint: http://s3}}\n"), write(t, dir, "g.yaml", secretYAML),
		},
	}
	for name, paths := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadS3(paths[0], paths[1]); !errors.Is(err, ErrIncomplete) {
				t.Fatalf("err = %v, want ErrIncomplete", err)
			}
		})
	}
}

func TestLoadS3DefaultsTheRegion(t *testing.T) {
	dir := t.TempDir()
	s3, err := LoadS3(write(t, dir, "a.yaml", "openpitrix: {s3: {endpoint: http://s3, bucket: b}}\n"), write(t, dir, "b.yaml", secretYAML))
	if err != nil {
		t.Fatal(err)
	}
	if s3.Region != "us-east-1" {
		t.Fatalf("region = %q", s3.Region)
	}
}
