package genesisartifact

import (
	"bytes"
	"cmp"
	"sync"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/trie"
)

type PartTrie struct {
	*trie.PartialStackTrie
	root []byte
}

func NewPartTrie(nibble byte) *PartTrie {
	p := &PartTrie{}
	p.PartialStackTrie = trie.NewPartialStackTrie(nibble, func(path []byte, _ common.Hash, blob []byte) {
		if len(path) == 1 {
			p.root = bytes.Clone(blob)
		}
	})
	return p
}

func EachPart(do func(i int) error) error {
	var errs [16]error
	var failed atomic.Bool
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i := range errs {
		slots <- struct{}{}
		if failed.Load() {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if errs[i] = do(i); errs[i] != nil {
				failed.Store(true)
			}
		})
	}
	wg.Wait()
	return cmp.Or(errs[:]...)
}

func StateRoot(parts *[16]*PartTrie) (common.Hash, error) {
	var children [17][]byte
	used, last := 0, 0
	for i, p := range parts {
		if hash := p.Hash(); p.root != nil {
			children[i] = hash[:]
			used, last = used+1, i
		}
	}
	switch used {
	case 0:
		return types.EmptyRootHash, nil
	case 1:
		root, _, _, err := trie.MountPartitionRoot(parts[last].root, byte(last))
		return root, err
	}
	_, root, err := trie.AssembleBranch(children)
	return root, err
}
