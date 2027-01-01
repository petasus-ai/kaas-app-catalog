// kaas-catalog puts the Petasus KaaS App Catalog in a cluster: the catalog's charts as
// built-in apps of the App Store (import), then its stack templates (sync-templates).
// The chart petasus-kaas-catalog runs both in its hook job after every install and upgrade,
// and sync-templates alone in its CronJob.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/petasus-ai/kaas-app-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-app-catalog/internal/config"
	"github.com/petasus-ai/kaas-app-catalog/internal/contract"
	"github.com/petasus-ai/kaas-app-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-app-catalog/internal/importer"
	"github.com/petasus-ai/kaas-app-catalog/internal/level"
	"github.com/petasus-ai/kaas-app-catalog/internal/registry"
	"github.com/petasus-ai/kaas-app-catalog/internal/requires"
	"github.com/petasus-ai/kaas-app-catalog/internal/templates"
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
	cmd.AddCommand(newImportCmd(g), newSyncCmd(g))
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

func newImportCmd(g *globalFlags) *cobra.Command {
	var (
		chartDir, importConfig string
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
			im := &importer.Importer{Client: c, Store: store, Config: ic, Descriptions: texts, Filter: filter, Switches: g.switches(), ImageRegistry: g.imageRegistry}
			return im.ImportDir(ctx, chartDir)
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
			s := &templates.Syncer{
				Apps: c, Dynamic: d, Filter: filter, Switches: g.switches(),
				ImageRegistry: g.imageRegistry, CatalogVersion: catalogVersion, Wait: waitFor,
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
