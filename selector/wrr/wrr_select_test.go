package wrr

import (
	"context"
	"fmt"
	"testing"

	"github.com/go-kratos/kratos/v3/selector"
)

// Replacing a node object must keep the address's running weight, but Pick
// must use the new node and its live weight, even after the order changes.
func TestPickAcrossDiscoveryUpdates(t *testing.T) {
	balancer := new(Builder).Build()
	a := &mockWeightedNode{address: "a", weight: 1}
	b := &mockWeightedNode{address: "b", weight: 3}
	replacement := &mockWeightedNode{address: "a", weight: 1}

	pick := func(want selector.WeightedNode, nodes ...selector.WeightedNode) {
		t.Helper()
		got, done, err := balancer.Pick(context.Background(), nodes)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("picked %p (%s), want %p (%s)", got, got.Address(), want, want.Address())
		}
		done(context.Background(), selector.DoneInfo{})
	}

	pick(b, a, b)
	pick(replacement, replacement, b) // tie, first in the current order wins
	pick(b, replacement, b)
	replacement.weight, b.weight = 3, 1
	pick(b, b, replacement) // retained weights make this a tie after reordering
	pick(replacement, b, replacement)
}

func TestPickSharedAddress(t *testing.T) {
	balancer := new(Builder).Build()
	first := &mockWeightedNode{address: "a", weight: 1}
	second := &mockWeightedNode{address: "a", weight: 2}
	other := &mockWeightedNode{address: "b", weight: 2}
	nodes := []selector.WeightedNode{first, second, other}

	for i, want := range []selector.WeightedNode{second, other} {
		got, _, err := balancer.Pick(context.Background(), nodes)
		if err != nil || got != want {
			t.Fatalf("pick %d: got %v, %v, want %v", i, got, err, want)
		}
	}
}

// BenchmarkSelect measures the default selector, including the direct node
// implementation used by HTTP and gRPC clients.
func BenchmarkSelect(b *testing.B) {
	for _, size := range []int{4, 64, 256} {
		s := New()
		nodes := make([]selector.Node, size)
		for i := range nodes {
			nodes[i] = selector.NewNode("grpc", fmt.Sprintf("10.0.0.%d:9000", i), nil)
		}
		s.Apply(nodes)
		ctx := context.Background()
		pick := func() {
			_, done, err := s.Select(ctx)
			if err != nil {
				b.Error(err)
				return
			}
			done(ctx, selector.DoneInfo{})
		}
		b.Run(fmt.Sprintf("%d/serial", size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				pick()
			}
		})
		b.Run(fmt.Sprintf("%d/parallel", size), func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					pick()
				}
			})
		})
	}
}
