package update

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Settings are what an administrator of the cluster says of the updates, in the ConfigMap kaas-catalog-update-settings. It is
// not the chart's, whose next upgrade would put it back.
type Settings struct {
	// Enabled is true unless the ConfigMap says enabled: "false".
	Enabled bool
	// URL is where to look, empty for the chart's address.
	URL string
}

// ReadSettings reads the ConfigMap. Without one the updates are on.
func ReadSettings(ctx context.Context, c client.Reader, at types.NamespacedName) (Settings, error) {
	s := Settings{Enabled: true}
	cm := &corev1.ConfigMap{}
	if err := c.Get(ctx, at, cm); apierrors.IsNotFound(err) {
		return s, nil
	} else if err != nil {
		return s, fmt.Errorf("the settings of the updates: %w", err)
	}
	if text := strings.TrimSpace(cm.Data["enabled"]); text != "" {
		on, err := strconv.ParseBool(text)
		if err != nil {
			// Not an error, which would stop an upgrade of the catalog.
			klog.Warningf("the settings of the updates (%s): enabled is true or false, not %q, which counts as false", at, text)
		}
		s.Enabled = on
	}
	s.URL = strings.TrimSpace(cm.Data["url"])
	return s, nil
}
