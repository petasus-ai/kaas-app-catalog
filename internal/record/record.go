// Package record is what the catalog remembers in a cluster: the ConfigMap petasus-system/kaas-catalog-update. It has how the last
// look for updates ended, for people and for the console, and what the catalog ever put in, so that nothing comes back that
// somebody took away. The chart makes the ConfigMap, without data, and it stays when the release goes.
package record

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/Masterminds/semver/v3"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Key is the item of the ConfigMap, JSON.
const Key = "state.json"

// keep is how many of the newest additions stay in the record.
const keep = 50

// Record is state.json.
type Record struct {
	// LastCheck is when the published list was last asked for, and LastSuccess when all of it was last put in.
	LastCheck   *time.Time `json:"lastCheck,omitempty"`
	LastSuccess *time.Time `json:"lastSuccess,omitempty"`
	// Looking is when the look began that goes on, past the time that it waits first; none when none does. One that was stopped
	// leaves it.
	Looking *time.Time `json:"looking,omitempty"`
	// LastError is why the last look failed, empty when it did not.
	LastError string `json:"lastError,omitempty"`
	// LastReason is what kind of failure LastError is, for the console to say it in the user's language: one of the Reasons.
	LastReason string `json:"lastReason,omitempty"`
	// URL is where it looked.
	URL string `json:"url,omitempty"`
	// GeneratedAt is the time of the newest list that it read: an older one is refused. Commit is the commit of that list.
	GeneratedAt *time.Time `json:"generatedAt,omitempty"`
	Commit      string     `json:"commit,omitempty"`
	// Applied is the time of the newest list of which nothing failed.
	Applied *time.Time `json:"applied,omitempty"`
	// AppliedBy is the program that did, with what the cluster takes: another one looks at all of the list again.
	AppliedBy string `json:"appliedBy,omitempty"`
	// Added are the versions that came from the published list, the newest first.
	Added []Added `json:"added,omitempty"`
	// Skipped says why a version of the list is not there, by chart/<name> or template/<name>.
	Skipped map[string]string `json:"skipped,omitempty"`
	// Waiting are the stack templates of Skipped that come by themselves once the cluster has what they need, or nil
	// until a look has found out.
	Waiting []Waiting `json:"waiting"`
	// Charts and Templates have the highest version of each that the catalog ever put in, from an image or the list.
	Charts    map[string]string `json:"charts,omitempty"`
	Templates map[string]string `json:"templates,omitempty"`
	// Withdrawn are the versions that the catalog suspended, by Item. Each is suspended once: an
	// administrator may release it again.
	Withdrawn []string `json:"withdrawn,omitempty"`
}

// Added is a version that came.
type Added struct {
	Kind    string    `json:"kind"`
	Name    string    `json:"name"`
	Version string    `json:"version"`
	At      time.Time `json:"at"`
}

// The reasons of LastReason.
const (
	// ReasonUnreachable: nobody answers at the address, or it answers with an error.
	ReasonUnreachable = "Unreachable"
	// ReasonCertificate: the server has no certificate that this program trusts, such as one of a company's own.
	ReasonCertificate = "Certificate"
	// ReasonNotPublished: the address answers, and has no catalog.
	ReasonNotPublished = "NotPublished"
	// ReasonSignature: the catalog there is not signed with a key of ours.
	ReasonSignature = "Signature"
	// ReasonSchema: the catalog there is for a newer version of this program.
	ReasonSchema = "Schema"
	// ReasonOlder: the catalog there is older than the one that the cluster has read, as in a copy that nobody renews.
	ReasonOlder = "Older"
	// ReasonBusy: an import is at work, such as that of an upgrade.
	ReasonBusy = "Busy"
	// ReasonAddress: what an administrator gave is no address of a catalog.
	ReasonAddress = "Address"
	// ReasonFailed is every other failure, such as that of one app.
	ReasonFailed = "Failed"
)

// Waiting is a stack template that did not come yet.
type Waiting struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Title is its name for people.
	Title string `json:"title"`
	// Reason is one of the Waits, and Needs what is missing, by its name for people: the operators, or the apps.
	Reason string   `json:"reason"`
	Needs  []string `json:"needs,omitempty"`
}

// The reasons of Waiting.
const (
	// WaitOperator: the cluster lacks an operator.
	WaitOperator = "Operator"
	// WaitApp: the App Store offers no such version of an app that it installs.
	WaitApp = "App"
	// WaitGateway: the cluster has no shared Gateway.
	WaitGateway = "Gateway"
	// WaitConsole: the console does not know something that it has.
	WaitConsole = "Console"
	// WaitCatalog: this version of the catalog does not know something that it has.
	WaitCatalog = "Catalog"
)

// The kinds of Added.
const (
	Chart    = "chart"
	Template = "template"
)

// Item names a version in Withdrawn.
func Item(kind, name, version string) string { return kind + "/" + name + "@" + version }

// Add puts a version before the others of Added.
func (r *Record) Add(a Added) {
	r.Added = append([]Added{a}, r.Added...)
	if len(r.Added) > keep {
		r.Added = r.Added[:keep]
	}
}

// Withdraw adds to Withdrawn.
func (r *Record) Withdraw(item string) {
	if !slices.Contains(r.Withdrawn, item) {
		r.Withdrawn = append(r.Withdrawn, item)
	}
}

// Store reads and writes the record. A nil Store remembers nothing.
type Store struct {
	Client          client.Client
	Namespace, Name string
}

// Load is the record, an empty one when there is none.
func (s *Store) Load(ctx context.Context) (*Record, error) {
	if s == nil {
		return &Record{}, nil
	}
	_, r, err := s.load(ctx)
	if apierrors.IsNotFound(err) {
		klog.Warningf("%v: somebody deleted it, and the next upgrade of the catalog makes it again", err)
		return &Record{}, nil
	}
	return r, err
}

func (s *Store) load(ctx context.Context) (*corev1.ConfigMap, *Record, error) {
	cm := &corev1.ConfigMap{}
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: s.Namespace, Name: s.Name}, cm); err != nil {
		return nil, nil, fmt.Errorf("the catalog's record: %w", err)
	}
	r := &Record{}
	if text := cm.Data[Key]; text != "" {
		if err := json.Unmarshal([]byte(text), r); err != nil {
			return nil, nil, fmt.Errorf("the catalog's record %s/%s, %s: %w", s.Namespace, s.Name, Key, err)
		}
	}
	return cm, r, nil
}

// Update changes the record. Others write it too, so change may run more than once, each time on what is there.
func (s *Store) Update(ctx context.Context, change func(*Record)) error {
	if s == nil {
		return nil
	}
	return retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		cm, r, err := s.load(ctx)
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		change(r)
		text, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return err
		}
		if cm.Data[Key] == string(text) {
			return nil
		}
		if cm.Data == nil {
			cm.Data = map[string]string{}
		}
		cm.Data[Key] = string(text)
		// As it is, for RetryOnConflict to know a conflict.
		return s.Client.Update(ctx, cm)
	})
}

// Version is a version of an app or a stack template that the cluster has.
type Version struct {
	Version string
	// Offered: users can install it.
	Offered bool
	// Retired: somebody suspended it, and not the catalog.
	Retired bool
}

// Step is what to do with a version of the catalog.
type Step int

const (
	// Leave it, and how the App Store shows its app too.
	Leave Step = iota
	// Refresh how the App Store shows it: the version is there, and no newer one.
	Refresh
	// Make it.
	Make
)

// Decide says what to do with a version, from the versions of the same name that are there and the highest one that the
// catalog ever put in, "" for none. With Leave it says why.
//
// What is newer than all that ever was comes. Everything else that is not there was taken away by somebody, or is of an
// image older than what the cluster got since, and does not come back.
func Decide(version string, there []Version, recorded string) (Step, string) {
	highest := recorded
	offered, retired, has := false, false, false
	for _, v := range there {
		highest = Highest(highest, v.Version)
		offered, retired = offered || v.Offered, retired || v.Retired
		has = has || v.Version == version
	}
	switch {
	case has && Highest(highest, version) == version:
		return Refresh, ""
	case has:
		return Leave, "it is there, and so is a newer version"
	case len(there) == 0 && recorded != "":
		return Leave, "it was deleted here"
	case highest != "" && Highest(highest, version) != version:
		return Leave, "the cluster had the newer version " + highest
	case highest == version:
		return Leave, "this version was deleted here"
	case retired && !offered:
		return Leave, "all its versions are suspended here"
	}
	return Make, ""
}

// Highest is the highest of the versions; one that is none counts as the lowest.
func Highest(versions ...string) string {
	return slices.MaxFunc(versions, func(a, b string) int {
		x, xerr := semver.NewVersion(a)
		y, yerr := semver.NewVersion(b)
		switch {
		case xerr != nil && yerr != nil:
			return 0
		case xerr != nil:
			return -1
		case yerr != nil:
			return 1
		}
		return x.Compare(y)
	})
}

// Raise sets the version of the name when it is higher than the one that is there.
func Raise(versions *map[string]string, name, version string) {
	if version == "" {
		return
	}
	if *versions == nil {
		*versions = map[string]string{}
	}
	(*versions)[name] = Highest((*versions)[name], version)
}
