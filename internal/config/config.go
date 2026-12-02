// Package config reads the App Store's S3 settings the way the console's controller manager
// does on a Petasus Kubernetes cluster: the address from the ConfigMap kubesphere-config (kubesphere.yaml,
// openpitrix.s3) and the keys from the Secret kubesphere-secret-config, whose item
// openpitrix.yaml holds them alone. The Secret's kubesphere.yaml is never read: it holds the
// JWT secret too.
package config

import (
	"errors"
	"fmt"
	"os"

	"sigs.k8s.io/yaml"
)

// Default paths, where the chart petasus-kaas-catalog mounts the two files.
const (
	DefaultConfigPath = "/etc/app-store/kubesphere.yaml"
	DefaultSecretPath = "/etc/app-store-keys/openpitrix.yaml"
)

// S3 is the App Store's S3 store, as openpitrix.s3 holds it.
type S3 struct {
	Endpoint        string `json:"endpoint,omitempty"`
	Region          string `json:"region,omitempty"`
	DisableSSL      bool   `json:"disableSSL"`
	ForcePathStyle  bool   `json:"forcePathStyle"`
	AccessKeyID     string `json:"accessKeyID,omitempty"`
	SecretAccessKey string `json:"secretAccessKey,omitempty"`
	SessionToken    string `json:"sessionToken,omitempty"`
	Bucket          string `json:"bucket,omitempty"`
}

// String names the store without its keys, for the log.
func (s *S3) String() string {
	return fmt.Sprintf("endpoint %s, bucket %s", s.Endpoint, s.Bucket)
}

// ErrIncomplete says that a file is missing or lacks a setting: the console may not have
// written it yet, and a mounted ConfigMap or Secret is updated in place, so a caller waits
// and reads again.
var ErrIncomplete = errors.New("the App Store's S3 settings are not complete")

// LoadS3 reads the store's address from configPath and its keys from secretPath, the second
// over the first.
func LoadS3(configPath, secretPath string) (*S3, error) {
	merged := map[string]interface{}{}
	for _, path := range []string{configPath, secretPath} {
		data, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("%w: %s is missing", ErrIncomplete, path)
			}
			return nil, err
		}
		doc := map[string]interface{}{}
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		merge(merged, doc)
	}

	openpitrix, _ := merged["openpitrix"].(map[string]interface{})
	raw, ok := openpitrix["s3"]
	if !ok {
		return nil, fmt.Errorf("%w: no openpitrix.s3 (is the App Store on?)", ErrIncomplete)
	}
	data, err := yaml.Marshal(raw)
	if err != nil {
		return nil, err
	}
	s3 := &S3{}
	if err := yaml.Unmarshal(data, s3); err != nil {
		return nil, fmt.Errorf("openpitrix.s3: %w", err)
	}
	if s3.Region == "" {
		s3.Region = "us-east-1"
	}
	switch {
	case s3.Endpoint == "":
		return nil, fmt.Errorf("%w: openpitrix.s3.endpoint is empty", ErrIncomplete)
	case s3.Bucket == "":
		return nil, fmt.Errorf("%w: openpitrix.s3.bucket is empty", ErrIncomplete)
	case s3.AccessKeyID == "" || s3.SecretAccessKey == "":
		return nil, fmt.Errorf("%w: openpitrix.s3 has no keys", ErrIncomplete)
	}
	return s3, nil
}

// merge writes src over dst, map by map, as the console's API server merges its Secret over
// its ConfigMap: a value that is not a map replaces dst's.
func merge(dst, src map[string]interface{}) {
	for k, v := range src {
		if sm, ok := v.(map[string]interface{}); ok {
			if dm, ok := dst[k].(map[string]interface{}); ok {
				merge(dm, sm)
				continue
			}
		}
		dst[k] = v
	}
}
