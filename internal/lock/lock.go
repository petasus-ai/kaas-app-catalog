// Package lock lets one program of the catalog at a time write into the App Store: the import of the add-on and the look for
// updates would otherwise both make a version that neither finds there.
package lock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"k8s.io/apimachinery/pkg/util/uuid"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ErrBusy says that another program had the lock all the time.
var ErrBusy = errors.New("another program of the catalog is at work")

// Hold runs f while it has the Lease, for which it waits no longer than wait. The context of f ends when the Lease is lost. A
// Lease whose program died is free after a minute.
func Hold(ctx context.Context, cfg *rest.Config, namespace, name string, wait time.Duration, f func(context.Context) error) error {
	clients, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	host, err := os.Hostname()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	held, done := make(chan struct{}), make(chan error, 1)
	elector, err := leaderelection.NewLeaderElector(leaderelection.LeaderElectionConfig{
		Lock: &resourcelock.LeaseLock{
			LeaseMeta:  metav1.ObjectMeta{Namespace: namespace, Name: name},
			Client:     clients.CoordinationV1(),
			LockConfig: resourcelock.ResourceLockConfig{Identity: host + "_" + string(uuid.NewUUID())},
		},
		LeaseDuration:   time.Minute,
		RenewDeadline:   40 * time.Second,
		RetryPeriod:     2 * time.Second,
		ReleaseOnCancel: true,
		Callbacks: leaderelection.LeaderCallbacks{
			OnStartedLeading: func(ctx context.Context) {
				close(held)
				done <- f(ctx)
				cancel()
			},
			OnStoppedLeading: func() {},
		},
	})
	if err != nil {
		return fmt.Errorf("the lock %s/%s: %w", namespace, name, err)
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	go func() {
		select {
		case <-held:
		case <-ctx.Done():
		case <-timer.C:
			cancel()
		}
	}()
	outer := ctx
	elector.Run(ctx)
	select {
	case <-held:
		// Also when the Lease was lost: f sees the end of its context, and comes back.
		return <-done
	default:
	}
	if err := context.Cause(outer); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return ErrBusy
}
