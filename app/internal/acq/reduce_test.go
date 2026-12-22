package acq

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

// extremesOf is the reduction made after all is read: each bucket's least
// and greatest of the samples, in the order they were first reached, or
// (least, greatest) for pairs.
func extremesOf(words []uint16, bucket int, pairs bool) []uint16 {
	var out []uint16
	for ; len(words) > 0; words = words[min(bucket, len(words)):] {
		b := words[:min(bucket, len(words))]
		lo, hi := slices.Min(b), slices.Max(b)
		if !pairs && slices.Index(b, hi) < slices.Index(b, lo) {
			lo, hi = hi, lo
		}
		out = append(out, lo, hi)
	}
	return out
}

func bytesOf(words []uint16) []byte {
	var b []byte
	for _, w := range words {
		b = binary.LittleEndian.AppendUint16(b, w)
	}
	return b
}

// reduceIn reduces samples at to end of stream, arriving in chunks of the
// sizes next gives.
func reduceIn(stream []uint16, at, end int, r Reduction, next func() int) (start, bucket int, out []uint16) {
	var t taker
	start, bucket, out = t.reduce(at, end, r, nil)
	for b := bytesOf(stream); len(b) > 0; {
		k := min(len(b), 2*max(next(), 1))
		t.add(b[:k])
		b = b[k:]
	}
	t.flush()
	return start, bucket, out
}

// The reduction made while a record is moved equals the one made after it
// was read, for every offset of the window in a bucket and of a block's and
// a chunk's end in one.
// TRLC-LINKS: REQ-HD-005
func TestReduceEqualsReduceAfterwards(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	stream := make([]uint16, 97)
	for i := range stream {
		stream[i] = uint16(rng.UintN(12))
	}
	for at := range 20 {
		for _, end := range []int{at + 1, at + 2, at + 31, at + 32, len(stream)} {
			for points := 1; points <= 33; points += 4 {
				for chunk := 1; chunk <= 23; chunk++ {
					for _, pairs := range []bool{false, true} {
						start, bucket, got := reduceIn(stream, at, end, Reduction{Points: points, Pairs: pairs}, func() int { return chunk })
						from, to := at, end
						if pairs {
							from = at &^ 1
							to = from + (end-at)&^1
							if bucket&1 != 0 {
								t.Fatalf("a bucket of %d splits a pair", bucket)
							}
						}
						want := extremesOf(stream[from:to], bucket, pairs)
						if start != from || !slices.Equal(got, want) || len(got) > 2*points {
							t.Fatalf("at %d to %d, %d points, chunks of %d, pairs %v: start %d %v, want %d %v", at, end, points, chunk, pairs, start, got, from, want)
						}
					}
				}
			}
		}
	}
}

// Any samples, window and chunks reduce as they do afterwards.
// TRLC-LINKS: REQ-HD-005
func FuzzReduce(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, uint8(1), uint8(2), uint64(3), false)
	f.Add([]byte{0, 0, 255, 255, 0, 0}, uint8(0), uint8(1), uint64(7), true)
	f.Fuzz(func(t *testing.T, data []byte, at, points uint8, seed uint64, pairs bool) {
		stream := make([]uint16, len(data)/2)
		for i := range stream {
			stream[i] = binary.LittleEndian.Uint16(data[2*i:])
		}
		a := int(at)
		if a >= len(stream) || points == 0 {
			return
		}
		rng := rand.New(rand.NewPCG(seed, 0))
		end := a + 1 + rng.IntN(len(stream)-a)
		start, bucket, got := reduceIn(stream, a, end, Reduction{Points: int(points), Pairs: pairs}, func() int { return 1 + rng.IntN(9) })
		to := end
		if pairs {
			to = start + (end-a)&^1
		}
		if want := extremesOf(stream[start:to], bucket, pairs); !slices.Equal(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

// A pulse one sample wide is in the reduced record wherever it lies.
// TRLC-LINKS: REQ-HD-005
func TestReduceKeepsOnePulse(t *testing.T) {
	stream := slices.Repeat([]uint16{0x8000}, 1000)
	for i := range stream {
		stream[i] = 0xF000
		_, _, got := reduceIn(stream, 0, len(stream), Reduction{Points: 7}, func() int { return 64 })
		if slices.Max(got) != 0xF000 {
			t.Fatalf("the pulse at sample %d is lost", i)
		}
		stream[i] = 0x8000
	}
}

func BenchmarkReduce(b *testing.B) {
	chunk := make([]byte, chunkBytes)
	for i := range chunk {
		chunk[i] = byte(i * 7)
	}
	b.SetBytes(chunkBytes)
	var tk taker
	dst := make([]uint16, 64)
	tk = taker{bucket: 1250}
	for b.Loop() {
		tk.left, tk.dst = chunkBytes, dst
		tk.add(chunk)
	}
}
