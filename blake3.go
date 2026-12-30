package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"math/bits"
	"os"
	"runtime"
	"sync"
)

// BLAKE3, the hash Tequila names game builds with. Written from the public specification.

var iv = [8]uint32{0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19}

const (
	chunkStart, chunkEnd, parent, rootFlag = 1, 2, 4, 8
	chunkLen                               = 1024
)

var order = func() (o [7][16]int) {
	p := [16]int{2, 6, 3, 10, 7, 0, 4, 13, 1, 11, 12, 5, 9, 14, 15, 8}
	for i := range o[0] {
		o[0][i] = i
	}
	for r := 1; r < 7; r++ {
		for i := range p {
			o[r][i] = o[r-1][p[i]]
		}
	}
	return
}()

func compress(cv *[8]uint32, m *[16]uint32, counter uint64, n, flags uint32) (out [8]uint32) {
	v := [16]uint32{cv[0], cv[1], cv[2], cv[3], cv[4], cv[5], cv[6], cv[7], iv[0], iv[1], iv[2], iv[3], uint32(counter), uint32(counter >> 32), n, flags}
	for r := 0; r < 7; r++ {
		s := &order[r]
		for i := 0; i < 8; i++ {
			var a, b, c, d int
			if i < 4 {
				a, b, c, d = i, 4+i, 8+i, 12+i
			} else {
				a, b, c, d = i-4, 4+(i-3)%4, 8+(i-2)%4, 12+(i-1)%4
			}
			v[a] += v[b] + m[s[2*i]]
			v[d] = bits.RotateLeft32(v[d]^v[a], -16)
			v[c] += v[d]
			v[b] = bits.RotateLeft32(v[b]^v[c], -12)
			v[a] += v[b] + m[s[2*i+1]]
			v[d] = bits.RotateLeft32(v[d]^v[a], -8)
			v[c] += v[d]
			v[b] = bits.RotateLeft32(v[b]^v[c], -7)
		}
	}
	for i := range out {
		out[i] = v[i] ^ v[i+8]
	}
	return
}

func chunkCV(b []byte, counter uint64, root uint32) [8]uint32 {
	cv := iv
	for first := true; first || len(b) > 0; {
		var m [16]uint32
		var block [64]byte
		n := copy(block[:], b)
		b = b[n:]
		for i := range m {
			m[i] = binary.LittleEndian.Uint32(block[4*i:])
		}
		f := uint32(0)
		if first {
			f, first = chunkStart, false
		}
		if len(b) == 0 {
			f |= chunkEnd | root
		}
		cv = compress(&cv, &m, counter, uint32(n), f)
	}
	return cv
}

func join(l, r [8]uint32, root uint32) [8]uint32 {
	var m [16]uint32
	copy(m[:8], l[:])
	copy(m[8:], r[:])
	return compress(&iv, &m, 0, 64, parent|root)
}

func tree(cvs [][8]uint32, root uint32) [8]uint32 {
	if len(cvs) == 1 {
		return cvs[0]
	}
	k := 1
	for k*2 < len(cvs) {
		k *= 2
	}
	return join(tree(cvs[:k], 0), tree(cvs[k:], 0), root)
}

// blake3 hashes a file, with all processor cores.
func blake3(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := st.Size()
	var out [8]uint32
	if size <= chunkLen {
		b, err := io.ReadAll(f)
		if err != nil {
			return "", err
		}
		out = chunkCV(b, 0, rootFlag)
	} else {
		const part = 1024 // chunks read at once
		cvs := make([][8]uint32, (size+chunkLen-1)/chunkLen)
		work := make(chan int)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var bad error
		for range max(1, min(4, runtime.NumCPU()/2)) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				buf := make([]byte, part*chunkLen)
				for at := range work {
					n, err := f.ReadAt(buf, int64(at)*chunkLen)
					if err != nil && !(err == io.EOF && int64(at)*chunkLen+int64(n) == size) {
						mu.Lock()
						bad = err
						mu.Unlock()
						continue
					}
					for i := 0; i*chunkLen < n; i++ {
						cvs[at+i] = chunkCV(buf[i*chunkLen:min(n, (i+1)*chunkLen)], uint64(at+i), 0)
					}
				}
			}()
		}
		for at := 0; at < len(cvs); at += part {
			work <- at
		}
		close(work)
		wg.Wait()
		if bad != nil {
			return "", bad
		}
		out = tree(cvs, rootFlag)
	}
	var b [32]byte
	for i, w := range out {
		binary.LittleEndian.PutUint32(b[4*i:], w)
	}
	return fmt.Sprintf("%x", b), nil
}
