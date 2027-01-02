// kaas-catalog puts the Petasus KaaS App Catalog in a cluster: the catalog's charts as
// built-in apps of the App Store (import), then its stack templates (sync-templates).
// The chart petasus-kaas-catalog runs both in its hook job after every install and upgrade,
// and sync-templates alone in its CronJob. update does the same from what the catalog publishes, in
// a CronJob of its own.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/config"
	"github.com/petasus-ai/kaas-catalog/internal/contract"
	"github.com/petasus-ai/kaas-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-catalog/internal/feed"
	"github.com/petasus-ai/kaas-catalog/internal/importer"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/lock"
	"github.com/petasus-ai/kaas-catalog/internal/record"
	"github.com/petasus-ai/kaas-catalog/internal/registry"
	"github.com/petasus-ai/kaas-catalog/internal/requires"
	"github.com/petasus-ai/kaas-catalog/internal/templates"
	"github.com/petasus-ai/kaas-catalog/internal/update"
)

// version is set at build time (-ldflags -X main.version=...).
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := newRootCmd().ExecuteContext(ctx); err != nil {
		klog.Error(err)
		klog.Flush()
		os.Exit(1)
	}
	klog.Flush()
}

type globalFlags struct {
	kubeconfig    string
	gpu           bool
	imageRegistry string
	level         string
	levelsFile    string
	updates       bool
	record        string
	settings      string
}

func newRootCmd() *cobra.Command {
	g := &globalFlags{}
	cmd := &cobra.Command{
		Use:           "kaas-catalog",
		Short:         "Put the Petasus KaaS App Catalog in the cluster",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	// klog's flags, hidden but -v.
	klogFlags := flag.NewFlagSet("klog", flag.ExitOnError)
	klog.InitFlags(klogFlags)
	cmd.PersistentFlags().AddGoFlagSet(klogFlags)
	klogFlags.VisitAll(func(f *flag.Flag) {
		if f.Name != "v" {
			_ = cmd.PersistentFlags().MarkHidden(f.Name)
		}
	})
	cmd.PersistentFlags().StringVar(&g.kubeconfig, "kubeconfig", "", "kubeconfig file; the pod's service account when empty")
	cmd.PersistentFlags().BoolVar(&g.gpu, "gpu", false, "put in the GPU examples (charts and templates that require gpu)")
	cmd.PersistentFlags().StringVar(&g.imageRegistry, "image-registry", "",
		"the prefix the site mirrors the catalog's images under, such as harbor.example:32443/kaas-catalog/: "+
			"the import puts it before the images of each chart, sync-templates fills ${IMAGE_REGISTRY} with it; "+
			"empty pulls each image from its own registry")
	cmd.PersistentFlags().StringVar(&g.level, "level", string(level.Standard),
		"how much of the catalog to put in: minimal, standard or full, each with the ones before it")
	cmd.PersistentFlags().StringVar(&g.levelsFile, "levels", "/catalog/levels.yaml", "the level of each chart and stack template")
	cmd.PersistentFlags().BoolVar(&g.updates, "updates", false,
		"the cluster looks for updates (the command update): once it has read a published list, how the App Store shows an app or a template comes from there, not from the image")
	cmd.PersistentFlags().StringVar(&g.record, "record", "", "the ConfigMap, <namespace>/<name>, that remembers what the catalog put in; empty remembers nothing")
	cmd.PersistentFlags().StringVar(&g.settings, "settings", "",
		"a ConfigMap, <namespace>/<name>, with which an administrator changes the updates: enabled, and url; it need not be there")
	cmd.PersistentPreRunE = func(*cobra.Command, []string) error {
		r, err := registry.Normalize(g.imageRegistry)
		if err != nil {
			return fmt.Errorf("--image-registry: %w", err)
		}
		g.imageRegistry = r
		if _, err := level.Parse(g.level); err != nil {
			return fmt.Errorf("--level: %w", err)
		}
		return nil
	}
	cmd.AddCommand(newImportCmd(g), newSyncCmd(g), newUpdateCmd(g))
	return cmd
}

func (g *globalFlags) switches() requires.Set {
	s := requires.Set{}
	if g.gpu {
		s[requires.GPU] = true
	}
	return s
}

// filter chooses the charts and templates of the cluster's level.
func (g *globalFlags) filter() (*level.Filter, error) {
	l, err := level.Parse(g.level)
	if err != nil {
		return nil, err
	}
	ls, err := level.Load(g.levelsFile)
	if err != nil {
		return nil, err
	}
	return &level.Filter{Level: l, Levels: ls}, nil
}

func (g *globalFlags) restConfig() (*rest.Config, error) {
	if g.kubeconfig == "" {
		if cfg, err := rest.InClusterConfig(); err == nil {
			return cfg, nil
		}
	}
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		&clientcmd.ClientConfigLoadingRules{ExplicitPath: g.kubeconfig, Precedence: clientcmd.NewDefaultClientConfigLoadingRules().Precedence},
		&clientcmd.ConfigOverrides{}).ClientConfig()
}

// clients are a controller-runtime client for the App Store's kinds and a dynamic client
// for the rest.
func (g *globalFlags) clients() (client.Client, dynamic.Interface, error) {
	cfg, err := g.restConfig()
	if err != nil {
		return nil, nil, fmt.Errorf("the cluster's address: %w", err)
	}
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		return nil, nil, err
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		return nil, nil, err
	}
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return nil, nil, err
	}
	d, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, nil, err
	}
	return c, d, nil
}

const lockUsage = "the Lease, <namespace>/<name>, that only one program of the catalog has while it writes into the App Store; empty does without"

// name splits <namespace>/<name>.
func name(flag, value string) (types.NamespacedName, error) {
	ns, n, _ := strings.Cut(value, "/")
	if ns == "" || n == "" || strings.Contains(n, "/") {
		return types.NamespacedName{}, fmt.Errorf("--%s: %q is not <namespace>/<name>", flag, value)
	}
	return types.NamespacedName{Namespace: ns, Name: n}, nil
}

// recordStore is the record's, nil without one.
func (g *globalFlags) recordStore(c client.Client) (*record.Store, error) {
	if g.record == "" {
		return nil, nil
	}
	at, err := name("record", g.record)
	if err != nil {
		return nil, err
	}
	return &record.Store{Client: c, Namespace: at.Namespace, Name: at.Name}, nil
}

// follows says whether the cluster looks for updates, and at which address when it is not the chart's.
func (g *globalFlags) follows(ctx context.Context, c client.Client) (bool, string, error) {
	if !g.updates || g.settings == "" {
		return g.updates, "", nil
	}
	at, err := name("settings", g.settings)
	if err != nil {
		return false, "", err
	}
	s, err := update.ReadSettings(ctx, c, at)
	return s.Enabled, s.URL, err
}

// hold runs f while it has the lease.
func (g *globalFlags) hold(ctx context.Context, lease string, wait time.Duration, f func(context.Context) error) error {
	if lease == "" {
		return f(ctx)
	}
	at, err := name("lock", lease)
	if err != nil {
		return err
	}
	cfg, err := g.restConfig()
	if err != nil {
		return err
	}
	return lock.Hold(ctx, cfg, at.Namespace, at.Name, wait, f)
}

func newImportCmd(g *globalFlags) *cobra.Command {
	var (
		chartDir, importConfig string
		lease                  string
		descriptionDir         string
		configPath, secretPath string
		timeout, poll          time.Duration
	)
	cmd := &cobra.Command{
		Use:   "import",
		Short: "Wait for the App Store, then put the catalog's charts in it as built-in apps",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			ic, err := importer.LoadConfig(importConfig)
			if err != nil {
				return err
			}
			texts, err := descriptions.Load(descriptionDir)
			if err != nil {
				return err
			}
			filter, err := g.filter()
			if err != nil {
				return err
			}
			c, d, err := g.clients()
			if err != nil {
				return err
			}
			checker := &contract.Checker{Client: c, Dynamic: d, ConfigPath: configPath, SecretPath: secretPath}
			store, err := checker.Wait(ctx, poll, timeout)
			if err != nil {
				return err
			}
			rec, err := g.recordStore(c)
			if err != nil {
				return err
			}
			follows, _, err := g.follows(ctx, c)
			if err != nil {
				return err
			}
			im := &importer.Importer{Client: c, Store: store, Config: ic, Descriptions: texts, Filter: filter, Switches: g.switches(), ImageRegistry: g.imageRegistry,
				Record: rec, FollowsUpdates: follows}
			return g.hold(ctx, lease, 3*time.Minute, func(ctx context.Context) error { return im.ImportDir(ctx, chartDir) })
		},
	}
	f := cmd.Flags()
	f.StringVar(&chartDir, "chart-dir", "/catalog/charts", "the chart packages (*.tgz) to import")
	f.StringVar(&importConfig, "import-config", "/catalog/import-config.yaml", "the apps' categories and names")
	f.StringVar(&descriptionDir, "descriptions", "/catalog/descriptions", "the apps' descriptions in the console's languages")
	f.StringVar(&configPath, "config", config.DefaultConfigPath, "the App Store's S3 address and bucket (the item kubesphere.yaml of the ConfigMap kubesphere-config)")
	f.StringVar(&secretPath, "secret-config", config.DefaultSecretPath, "the App Store's S3 keys (the item openpitrix.yaml of the Secret kubesphere-secret-config)")
	f.DurationVar(&timeout, "timeout", 15*time.Minute, "how long to wait for the App Store before failing")
	f.DurationVar(&poll, "poll", 10*time.Second, "how often to look while waiting")
	f.StringVar(&lease, "lock", "", lockUsage)
	return cmd
}

func newSyncCmd(g *globalFlags) *cobra.Command {
	var (
		templateDir, catalogVersion string
		waitFor                     time.Duration
	)
	cmd := &cobra.Command{
		Use:   "sync-templates",
		Short: "Make the catalog's stack templates the cluster can take and does not have yet",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			list, err := templates.Load(templateDir)
			if err != nil {
				return err
			}
			filter, err := g.filter()
			if err != nil {
				return err
			}
			c, d, err := g.clients()
			if err != nil {
				return err
			}
			rec, err := g.recordStore(c)
			if err != nil {
				return err
			}
			follows, _, err := g.follows(ctx, c)
			if err != nil {
				return err
			}
			s := &templates.Syncer{
				Apps: c, Dynamic: d, Filter: filter, Switches: g.switches(),
				ImageRegistry: g.imageRegistry, CatalogVersion: catalogVersion, Wait: waitFor,
				Record: rec, FollowsUpdates: follows,
			}
			res, err := s.Sync(ctx, list)
			if err != nil {
				return err
			}
			klog.Infof("made %d stack templates, skipped %d", len(res.Made), len(res.Skipped))
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&templateDir, "template-dir", "/catalog/templates", "the stack templates (*.yaml)")
	f.StringVar(&catalogVersion, "catalog-version", "", "the catalog's version, a label of the templates it makes")
	f.DurationVar(&waitFor, "wait", 0, "how long to wait for the App Store to have the templates' apps; 0 does not wait")
	return cmd
}

func newUpdateCmd(g *globalFlags) *cobra.Command {
	var (
		url, lease, configPath, secretPath string
		delay, waitFor                     time.Duration
	)
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Put in what the catalog published since, from its signed list",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if g.imageRegistry != "" {
				return errors.New("a site that mirrors the catalog's images gets its updates with the image: what is published needs images that the mirror does not have")
			}
			l, err := level.Parse(g.level)
			if err != nil {
				return err
			}
			c, d, err := g.clients()
			if err != nil {
				return err
			}
			g.updates = true
			on, other, err := g.follows(ctx, c)
			if err != nil {
				return err
			}
			if !on {
				klog.Infof("the updates are off (%s)", g.settings)
				return nil
			}
			if other != "" {
				url = other
			}
			rec, err := g.recordStore(c)
			if err != nil {
				return err
			}
			keys, err := feed.Keys()
			if err != nil {
				return err
			}
			published, err := feed.NewClient(url, keys)
			if err != nil {
				// Where the console reads it: an administrator gave the address.
				now := time.Now().UTC().Truncate(time.Second)
				return errors.Join(err, rec.Update(ctx, func(r *record.Record) {
					r.LastCheck, r.LastError, r.LastReason, r.URL = &now, err.Error(), record.ReasonAddress, url
				}))
			}
			if delay > 0 {
				// The clusters do not all ask in the same second.
				wait := rand.N(delay)
				klog.Infof("looking at %s in %s", url, wait.Round(time.Second))
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(wait):
				}
			}
			im := &importer.Importer{Client: c, Switches: g.switches()}
			checker := &contract.Checker{Client: c, Dynamic: d, ConfigPath: configPath, SecretPath: secretPath}
			u := &update.Updater{
				Feed: published, URL: url, Level: l, Version: version, Record: rec, Importer: im,
				Syncer: &templates.Syncer{Apps: c, Dynamic: d, Wait: waitFor, Record: rec},
				Ready: func(ctx context.Context) (err error) {
					im.Store, err = checker.Check(ctx)
					return err
				},
				Hold: func(ctx context.Context, f func(context.Context) error) error {
					return g.hold(ctx, lease, 5*time.Minute, f)
				},
			}
			return u.Run(ctx)
		},
	}
	f := cmd.Flags()
	f.StringVar(&url, "url", feed.Address, "where the catalog is published; the setting url goes before it")
	f.DurationVar(&delay, "delay", 0, "wait for some time up to this before looking")
	f.DurationVar(&waitFor, "wait", 3*time.Minute, "how long to wait for the App Store to have the apps that came, for the templates that install them")
	f.StringVar(&configPath, "config", config.DefaultConfigPath, "as of import")
	f.StringVar(&secretPath, "secret-config", config.DefaultSecretPath, "as of import")
	f.StringVar(&lease, "lock", "", lockUsage)
	return cmd
}
