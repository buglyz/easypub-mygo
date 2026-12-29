package mobi

import (
	"container/heap"
	"sort"
)

type huffNode struct {
	freq  int
	sym   int
	left  *huffNode
	right *huffNode
}

type huffHeap []*huffNode

func (h huffHeap) Len() int           { return len(h) }
func (h huffHeap) Less(i, j int) bool { return h[i].freq < h[j].freq }
func (h huffHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *huffHeap) Push(x any)        { *h = append(*h, x.(*huffNode)) }
func (h *huffHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

// assignBoundedCodeLengths 构建 Huffman 树并确保最大码长不超过 maxBits（Kraft 不等式严格平衡）。
func assignBoundedCodeLengths(symbols []huffSymbol, maxBits int) {
	h := make(huffHeap, len(symbols))
	for i, s := range symbols {
		h[i] = &huffNode{freq: s.freq, sym: i}
	}
	heap.Init(&h)
	for h.Len() > 1 {
		a := heap.Pop(&h).(*huffNode)
		b := heap.Pop(&h).(*huffNode)
		heap.Push(&h, &huffNode{freq: a.freq + b.freq, sym: -1, left: a, right: b})
	}
	var walk func(n *huffNode, depth int)
	walk = func(n *huffNode, depth int) {
		if n.sym >= 0 {
			if depth == 0 {
				depth = 1
			}
			symbols[n.sym].bitLen = depth
			return
		}
		walk(n.left, depth+1)
		walk(n.right, depth+1)
	}
	walk(h[0], 0)

	exceed := false
	for _, s := range symbols {
		if s.bitLen > maxBits {
			exceed = true
			break
		}
	}
	if !exceed {
		return
	}

	order := make([]int, len(symbols))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		return symbols[order[i]].bitLen > symbols[order[j]].bitLen
	})

	kraftLimit := uint64(1) << maxBits
	var kraft uint64
	for _, idx := range order {
		if symbols[idx].bitLen > maxBits {
			symbols[idx].bitLen = maxBits
		}
		kraft += uint64(1) << (maxBits - symbols[idx].bitLen)
	}
	for kraft > kraftLimit {
		for i := len(order) - 1; i >= 0 && kraft > kraftLimit; i-- {
			idx := order[i]
			if symbols[idx].bitLen < maxBits {
				kraft -= uint64(1) << (maxBits - symbols[idx].bitLen)
				symbols[idx].bitLen++
				kraft += uint64(1) << (maxBits - symbols[idx].bitLen)
			}
		}
	}
	for kraft < kraftLimit {
		for _, idx := range order {
			if symbols[idx].bitLen > 1 {
				add := uint64(1) << (maxBits - symbols[idx].bitLen)
				if kraft+add <= kraftLimit {
					symbols[idx].bitLen--
					kraft += add
				}
			}
		}
	}
}
