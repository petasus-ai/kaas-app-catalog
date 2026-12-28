package requires

import (
	"reflect"
	"testing"
)

func TestCRDs(t *testing.T) {
	s := Parse("gpu, crd:kafkas.kafka.strimzi.io,shared-gateway, crd:, crd:flinkdeployments.flink.apache.org")
	want := []string{"flinkdeployments.flink.apache.org", "kafkas.kafka.strimzi.io"}
	if got := s.CRDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := Parse("gpu").CRDs(); len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}
