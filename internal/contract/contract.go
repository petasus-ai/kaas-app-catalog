// Package contract waits for what the import needs from the console (the catalog's README,
// "What the catalog expects"): the App Store's API, its S3 settings and bucket, and the
// workspace system-workspace. The cluster's Cluster API add-on provider may install the
// catalog before the console or beside it, so the import waits for them for a while before it
// fails and the release is tried again.
package contract

import (
	"context"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/petasus-ai/kaas-app-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-app-catalog/internal/config"
	"github.com/petasus-ai/kaas-app-catalog/internal/constants"
	"github.com/petasus-ai/kaas-app-catalog/internal/s3"
)

// Workspaces is the console's workspace API.
var Workspaces = schema.GroupVersionResource{Group: "tenant.kubesphere.io", Version: "v1alpha1", Resource: "workspaces"}

// Checker checks the contract.
type Checker struct {
	Client  client.Client
	Dynamic dynamic.Interface
	// ConfigPath and SecretPath are the App Store's S3 settings (config.LoadS3).
	ConfigPath, SecretPath string
	// Connect reaches the S3 store; s3.New when nil.
	Connect func(context.Context, *config.S3) (s3.Uploader, error)
}

// Wait checks the contract every poll until it holds, and returns the store, or fails after
// timeout with what was still missing.
func (c *Checker) Wait(ctx context.Context, poll, timeout time.Duration) (s3.Uploader, error) {
	var store s3.Uploader
	var last error
	// Each check runs on ctx, not on the poll's deadline, which would cut the last one short
	// (the client's rate limiter refuses a wait past it) and hide what was missing.
	err := wait.PollUntilContextTimeout(ctx, poll, timeout, true, func(context.Context) (bool, error) {
		s, err := c.Check(ctx)
		if err == nil {
			store = s
			return true, nil
		}
		last = err
		klog.Infof("waiting for the App Store: %v", err)
		return false, nil
	})
	if err != nil {
		if last != nil {
			return nil, fmt.Errorf("the App Store is not ready after %s: %w", timeout, last)
		}
		return nil, err
	}
	return store, nil
}

// Check checks the contract once.
func (c *Checker) Check(ctx context.Context) (s3.Uploader, error) {
	for _, list := range []client.ObjectList{&v1alpha1.HelmApplicationList{}, &v1alpha1.HelmApplicationVersionList{}, &v1alpha1.HelmCategoryList{}} {
		if err := c.Client.List(ctx, list, client.Limit(1)); err != nil {
			if meta.IsNoMatchError(err) || apierrors.IsNotFound(err) {
				return nil, fmt.Errorf("no App Store API yet (%T): %w", list, err)
			}
			return nil, err
		}
	}
	if _, err := c.Dynamic.Resource(Workspaces).Get(ctx, constants.SystemWorkspace, metav1.GetOptions{}); err != nil {
		return nil, fmt.Errorf("the workspace %s: %w", constants.SystemWorkspace, err)
	}
	opts, err := config.LoadS3(c.ConfigPath, c.SecretPath)
	if err != nil {
		return nil, err
	}
	connect := c.Connect
	if connect == nil {
		connect = func(ctx context.Context, o *config.S3) (s3.Uploader, error) { return s3.New(ctx, o) }
	}
	store, err := connect(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("the App Store's S3 store (%s): %w", opts, err)
	}
	return store, nil
}
