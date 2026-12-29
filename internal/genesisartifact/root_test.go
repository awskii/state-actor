package genesisartifact_test

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/trie"
	"github.com/stretchr/testify/require"

	ga "github.com/ethereum/state-actor/internal/genesisartifact"
)

func TestStateRoot(t *testing.T) {
	rng := rand.NewChaCha8([32]byte{1})
	random := func(n int, prefix ...byte) []common.Hash {
		keys := make([]common.Hash, n)
		for i := range keys {
			_, _ = rng.Read(keys[i][:])
			copy(keys[i][:], prefix)
		}
		return keys
	}
	for name, keys := range map[string][]common.Hash{
		"none":                            nil,
		"one":                             random(1),
		"two":                             random(2),
		"many":                            random(300),
		"one part, branch":                {{0x61}, {0x62}},
		"one part, two keys, long prefix": random(2, 0x6a, 0xbc, 0xde),
		"one part, many, long prefix":     random(300, 0x6a, 0xbc, 0xde),
	} {
		t.Run(name, func(t *testing.T) {
			slices.SortFunc(keys, common.Hash.Cmp)
			want := trie.NewStackTrie(nil)
			var parts [16]*ga.PartTrie
			for i := range parts {
				parts[i] = ga.NewPartTrie(byte(i))
			}
			for i, key := range keys {
				value := bytes.Repeat([]byte{byte(i)}, 40)
				require.NoError(t, want.Update(key[:], value))
				require.NoError(t, parts[key[0]>>4].Update(key[:], value))
			}
			root, err := ga.StateRoot(&parts)
			require.NoError(t, err)
			require.Equal(t, want.Hash(), root)
		})
	}
}

func TestEachPart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var ends [16]chan error
		for i := range ends {
			ends[i] = make(chan error, 1)
		}
		var started atomic.Int64
		result := make(chan error, 1)
		go func() {
			result <- ga.EachPart(func(i int) error {
				started.Add(1)
				return <-ends[i]
			})
		}()
		startedAfter := func(want int64) {
			synctest.Wait()
			require.Equal(t, want, started.Load())
		}
		startedAfter(4)
		ends[1] <- nil
		startedAfter(5)
		low, high := errors.New("part 2"), errors.New("part 4")
		ends[4] <- high
		startedAfter(5)
		ends[2] <- low
		ends[0] <- nil
		ends[3] <- nil
		require.Equal(t, low, <-result)
		require.EqualValues(t, 5, started.Load())
	})
}

func TestEachPartGoexit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_ = ga.EachPart(func(int) error {
			runtime.Goexit()
			return nil
		})
	})
}
