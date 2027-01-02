package charts

import (
	"bytes"
	"reflect"
	"testing"
	"time"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
)

func TestTwoPackagesOfAChartAreTheSame(t *testing.T) {
	t.Parallel()
	at := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	pack := func(version, text string, at time.Time) []byte {
		t.Helper()
		sub := &chart.Chart{Metadata: &chart.Metadata{Name: "db", Version: "1.0.0", APIVersion: "v2"},
			Files: []*chart.File{{Name: "README.md", Data: []byte(text)}}}
		c := &chart.Chart{Metadata: &chart.Metadata{Name: "shop", Version: version, APIVersion: "v2"}}
		c.AddDependency(sub)
		data, err := Pack(c, at)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	a := pack("1.0.0", "a", at)
	if !bytes.Equal(a, pack("1.0.0", "a", at)) {
		t.Error("two packages of the same differ")
	}
	c, err := loader.LoadArchive(bytes.NewReader(a))
	if err != nil || c.Name() != "shop" || len(c.Dependencies()) != 1 {
		t.Errorf("Helm reads %v, %v", c, err)
	}
	for name, try := range map[string]struct {
		other []byte
		want  []string
	}{
		"another time":    {pack("1.0.0", "a", at.Add(time.Hour)), nil},
		"another text":    {pack("1.0.0", "b", at), []string{"shop/charts/db/README.md"}},
		"another version": {pack("1.0.1", "a", at), []string{"shop/Chart.yaml"}},
	} {
		if got, err := Differ(a, try.other); err != nil || !reflect.DeepEqual(got, try.want) {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}
