package wrr

import (
	"context"
	"slices"
	"sync"

	"github.com/go-kratos/kratos/v3/selector"
	"github.com/go-kratos/kratos/v3/selector/node/direct"
)

const (
	// Name is wrr(Weighted Round Robin) balancer name
	Name = "wrr"
)

var _ selector.Balancer = (*Balancer)(nil)

// Option is wrr builder option.
type Option func(o *options)

// options is wrr builder options
type options struct{}

// Balancer is a wrr balancer.
type Balancer struct {
	mu        sync.Mutex
	order     []nodeWeight
	spare     []nodeWeight
	byAddress map[string]int
}

type nodeWeight struct {
	address string
	slot    int // First occurrence of this address owns its running weight.
	current float64
}

func (p *Balancer) sameOrder(nodes []selector.WeightedNode) bool {
	if len(nodes) != len(p.order) {
		return false
	}
	for i, node := range nodes {
		if node.Address() != p.order[i].address {
			return false
		}
	}
	return true
}

// Carry weights by address when discovery or a request filter changes the order.
// Build in a separate slice so a move cannot overwrite a weight still needed.
func (p *Balancer) reorder(nodes []selector.WeightedNode) {
	next := slices.Grow(p.spare, len(nodes))[:len(nodes)]
	for i, node := range nodes {
		address := node.Address()
		next[i] = nodeWeight{address: address}
		if slot, ok := p.byAddress[address]; ok {
			next[i].current = p.order[slot].current
		}
	}

	clear(p.byAddress)
	for i := range next {
		address := next[i].address
		slot, ok := p.byAddress[address]
		if !ok {
			slot = i
			p.byAddress[address] = i
		}
		next[i].slot = slot
	}

	// Drop references to departed addresses before reusing the storage.
	clear(p.order)
	p.spare, p.order = p.order[:0], next
}

// New random a selector.
func New(opts ...Option) selector.Selector {
	return NewBuilder(opts...).Build()
}

// Pick is pick a weighted node.
func (p *Balancer) Pick(_ context.Context, nodes []selector.WeightedNode) (selector.WeightedNode, selector.DoneFunc, error) {
	if len(nodes) == 0 {
		return nil, nil, selector.ErrNoAvailable
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.sameOrder(nodes) {
		p.reorder(nodes)
	}

	// Smooth weighted round robin. Keep the live node and its effective
	// weight fresh even when the address order is unchanged.
	var selected selector.WeightedNode
	var totalWeight, selectWeight float64
	var selectedSlot int
	for i, node := range nodes {
		weight := node.Weight()
		totalWeight += weight
		slot := p.order[i].slot
		p.order[slot].current += weight
		if selected == nil || selectWeight < p.order[slot].current {
			selected = node
			selectedSlot = slot
			selectWeight = p.order[slot].current
		}
	}
	p.order[selectedSlot].current = selectWeight - totalWeight

	d := selected.Pick()
	return selected, d, nil
}

// NewBuilder returns a selector builder with wrr balancer
func NewBuilder(opts ...Option) selector.Builder {
	var option options
	for _, opt := range opts {
		opt(&option)
	}
	return &selector.DefaultBuilder{
		Balancer: &Builder{},
		Node:     &direct.Builder{},
	}
}

// Builder is wrr builder
type Builder struct{}

// Build creates Balancer
func (b *Builder) Build() selector.Balancer {
	return &Balancer{byAddress: make(map[string]int)}
}
