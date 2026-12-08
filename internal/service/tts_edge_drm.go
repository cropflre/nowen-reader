package service

import (
	"encoding/binary"
	"encoding/hex"
	"math/bits"
	"strconv"
	"strings"
	"time"
)

// ============================================================
// Microsoft Edge Sec-MS-GEC v2 令牌生成
//
// 对应开源 edge-tts >= 7.3.0 的 drm.py：
// 令牌格式为 "<16 位大写十六进制 CS64>-<64 位大写十六进制 SHA256>"，
// 以 Windows 纪元下按 5 分钟取整的 100 纳秒刻度 + TrustedClientToken 为输入。
// ============================================================

var edgeSHA256Initial = [8]uint32{
	0x6A09E667, 0xBB67AE85, 0x3C6EF372, 0xA54FF53A,
	0x510E527F, 0x9B05688C, 0x1F83D9AB, 0x5BE0CD19,
}

var edgeSHA256State = [8]uint32{
	0xFD9FBEA2, 0x91243CE7, 0xBE499094, 0xCD2E1E0A,
	0x6C006F49, 0x04BD35AB, 0xFEB0A7E4, 0x03EFFBD2,
}

var edgeSHA256Schedule = [14]uint32{
	0xEB24BF9E, 0x1558691F, 0xA0C09EE2, 0x0CFA32BA,
	0xA622EE8C, 0xD1DD9491, 0xC0DD25A0, 0xF9E70AB6,
	0xF0C31573, 0x7058CE4E, 0x7188E606, 0x00E5AB33,
	0xD258B060, 0x72766564,
}

var edgeSHA256RoundConstants = [64]uint32{
	0x428A2F98, 0x71374491, 0xB5C0FBCF, 0xE9B5DBA5,
	0x3956C25B, 0x59F111F1, 0x923F82A4, 0xAB1C5ED5,
	0xD807AA98, 0x12835B01, 0x243185BE, 0x550C7DC3,
	0x72BE5D74, 0x80DEB1FE, 0x9BDC06A7, 0xC19BF174,
	0xE49B69C1, 0xEFBE4786, 0x0FC19DC6, 0x240CA1CC,
	0x2DE92C6F, 0x4A7484AA, 0x5CB0A9DC, 0x76F988DA,
	0x983E5152, 0xA831C66D, 0xB00327C8, 0xBF597FC7,
	0xC6E00BF3, 0xD5A79147, 0x06CA6351, 0x14292967,
	0x27B70A85, 0x2E1B2138, 0x4D2C6DFC, 0x53380D13,
	0x650A7354, 0x766A0ABB, 0x81C2C92E, 0x92722C85,
	0xA2BFE8A1, 0xA81A664B, 0xC24B8B70, 0xC76C51A3,
	0xD192E819, 0xD6990624, 0xF40E3585, 0x106AA070,
	0x19A4C116, 0x1E376C08, 0x2748774C, 0x34B0BCB5,
	0x391C0CB3, 0x4ED8AA4A, 0x5B9CCA4F, 0x682E6FF3,
	0x748F82EE, 0x78A5636F, 0x84C87814, 0x8CC70208,
	0x90BEFFFA, 0xA4506CEB, 0xBEF9A3F7, 0xC67178F2,
}

const (
	edgeSHA256Adjustment       uint32 = 0xC9DC06A7
	edgeSHA256Sigma0Adjustment uint32 = 0x059C0B80
	edgeSHA256Sigma1Adjustment uint32 = 0x000B92C0
)

var edgeSHA256BlockConstants = func() [64]uint32 {
	c := edgeSHA256RoundConstants
	c[14] = edgeSHA256Adjustment
	return c
}()

var edgeCS64Coefficients = [14][2]uint32{
	{0xE82E91B1, 0xB32700D0},
	{0x44DE24C6, 0x88DFF51D},
	{0x3BEB65BC, 0x29514038},
	{0xC89C5933, 0xB328CBDF},
	{0x8D1EC211, 0xD405B4D5},
	{0x314EF5D5, 0x26E55F3C},
	{0xE92491B1, 0x607801C6},
	{0xF0A5B9D5, 0x82B2C1FB},
	{0x06064CF3, 0xFA51A3DA},
	{0xDA79FA60, 0x207CC464},
	{0xBED20560, 0x3C3C74F3},
	{0x89F9C9F8, 0xD2D14B61},
	{0x35FA38C6, 0xBB04A2C1},
	{0xCB49E3C6, 0xC5626167},
}

const (
	edgeCS64Factor      uint32 = 0x82893933
	edgeCS64Adjustment0 uint32 = 0xF2F90B1A
	edgeCS64Adjustment1 uint32 = 0x0B1A0000
)

// edgeSecMSGECInput 返回 Sec-MS-GEC 的哈希原文：Windows 纪元下按 5 分钟取整的
// 100 纳秒刻度 + TrustedClientToken。
func edgeSecMSGECInput(now time.Time) string {
	ticks := now.Unix() + edgeWindowsEpochSeconds
	ticks -= ticks % 300
	return strconv.FormatInt(ticks*10_000_000, 10) + edgeTrustedClientToken
}

// edgeSecMSGEC 生成 Sec-MS-GEC v2 令牌（"<16位CS64>-<64位SHA256>"）。
func edgeSecMSGEC(now time.Time) string {
	data := []byte(edgeSecMSGECInput(now))
	digest := edgeSecMSGECSHA256(data)
	w0, w1 := edgeSecMSGECCS64(data, digest)
	var cs64 [8]byte
	binary.LittleEndian.PutUint32(cs64[0:4], w0)
	binary.LittleEndian.PutUint32(cs64[4:8], w1)
	return strings.ToUpper(hex.EncodeToString(cs64[:])) + "-" + strings.ToUpper(hex.EncodeToString(digest[:]))
}

func edgeSHA256Sigma0(v uint32) uint32 {
	return bits.RotateLeft32(v, -7) ^ bits.RotateLeft32(v, -18) ^ (v >> 3)
}

func edgeSHA256Sigma1(v uint32) uint32 {
	return bits.RotateLeft32(v, -17) ^ bits.RotateLeft32(v, -19) ^ (v >> 10)
}

func edgeSHA256ExpandSchedule(words *[64]uint32, firstWord int) {
	for i := firstWord; i < 64; i++ {
		words[i] = edgeSHA256Sigma1(words[i-2]) + words[i-7] + edgeSHA256Sigma0(words[i-15]) + words[i-16]
	}
}

func edgeSHA256Rounds(state [8]uint32, words *[64]uint32, firstRound int) [8]uint32 {
	a, b, c, d, e, f, g, h := state[0], state[1], state[2], state[3], state[4], state[5], state[6], state[7]
	k := &edgeSHA256RoundConstants
	if firstRound == 14 {
		k = &edgeSHA256BlockConstants
	}
	for i := firstRound; i < 64; i++ {
		s1 := bits.RotateLeft32(e, -6) ^ bits.RotateLeft32(e, -11) ^ bits.RotateLeft32(e, -25)
		ch := g ^ (e & (f ^ g))
		t1 := h + s1 + ch + k[i] + words[i]
		s0 := bits.RotateLeft32(a, -2) ^ bits.RotateLeft32(a, -13) ^ bits.RotateLeft32(a, -22)
		maj := (a & b) | (c & (a | b))
		t2 := s0 + maj
		h, g, f, e, d, c, b, a = g, f, e, d+t1, c, b, a, t1+t2
	}
	return [8]uint32{a, b, c, d, e, f, g, h}
}

func edgeSHA256Init(prefix []byte) [8]uint32 {
	var words [64]uint32
	words[14] = uint32(prefix[0])<<16 | uint32(prefix[1])<<8 | uint32(prefix[2])
	words[15] = binary.BigEndian.Uint32(prefix[3:7])
	for i := 16; i < 30; i++ {
		v := edgeSHA256Schedule[i-16]
		if i-2 >= 14 {
			s1 := edgeSHA256Sigma1(words[i-2])
			if i == 16 {
				s1 ^= edgeSHA256Sigma1Adjustment
			}
			v += s1
		}
		if i-7 >= 14 {
			v += words[i-7]
		}
		if i-15 >= 14 {
			s0 := edgeSHA256Sigma0(words[i-15])
			if i == 29 {
				s0 ^= edgeSHA256Sigma0Adjustment
			}
			v += s0
		}
		words[i] = v
	}
	words[30] = edgeSHA256Sigma1(words[28]) +
		words[23] +
		edgeSHA256Sigma0(words[15]) +
		words[14] +
		edgeSHA256Adjustment -
		edgeSHA256RoundConstants[14]
	edgeSHA256ExpandSchedule(&words, 31)
	working := edgeSHA256Rounds(edgeSHA256State, &words, 14)
	var out [8]uint32
	for i := range out {
		out[i] = edgeSHA256Initial[i] + working[i]
	}
	return out
}

func edgeSecMSGECSHA256(data []byte) [32]byte {
	length := 57 + len(data)
	padZeros := (55 - length%64 + 64) % 64
	padded := make([]byte, 0, len(data)-7+1+padZeros+8)
	padded = append(padded, data[7:]...)
	padded = append(padded, 0x80)
	padded = append(padded, make([]byte, padZeros)...)
	padded = binary.BigEndian.AppendUint64(padded, uint64(length)*8)

	state := edgeSHA256Init(data[:7])
	for offset := 0; offset < len(padded); offset += 64 {
		var words [64]uint32
		for i := 0; i < 16; i++ {
			words[i] = binary.BigEndian.Uint32(padded[offset+i*4 : offset+i*4+4])
		}
		edgeSHA256ExpandSchedule(&words, 16)
		working := edgeSHA256Rounds(state, &words, 0)
		for i := range state {
			state[i] += working[i]
		}
	}
	var out [32]byte
	for i, w := range state {
		binary.BigEndian.PutUint32(out[i*4:i*4+4], w)
	}
	return out
}

func edgeWordsLE4Even(data []byte) []uint32 {
	if len(data) == 0 {
		return nil
	}
	pad := (4 - len(data)%4) % 4
	padded := make([]byte, len(data)+pad)
	copy(padded, data)
	wordCount := len(padded) / 4
	words := make([]uint32, wordCount, wordCount+1)
	for i := 0; i < wordCount; i++ {
		words[i] = binary.LittleEndian.Uint32(padded[i*4 : i*4+4])
	}
	if len(words)%2 != 0 {
		words = append(words, 0)
	}
	return words
}

func edgeSecMSGECCS64(data []byte, digest [32]byte) (uint32, uint32) {
	keyA := binary.LittleEndian.Uint32(digest[0:4]) | 1
	keyB := binary.LittleEndian.Uint32(digest[4:8]) | 1
	factors := [2]uint32{keyA * edgeCS64Factor, keyB * edgeCS64Factor}

	prefixed := make([]byte, 1+len(data))
	copy(prefixed[1:], data)
	dataWords := edgeWordsLE4Even(prefixed)

	total := len(edgeCS64Coefficients) + len(dataWords)
	terms := make([]uint32, 0, total)
	offsets := make([]uint32, 0, total)
	for i, pair := range edgeCS64Coefficients {
		terms = append(terms, pair[0]*factors[i%2])
		offsets = append(offsets, pair[1])
	}
	for i, word := range dataWords {
		var term, offset uint32
		if i%2 == 0 {
			term = word * keyA
			offset = bits.RotateLeft32(word, 16) * 0xEF0569FB
		} else {
			term = word * keyB
			offset = bits.RotateLeft32(word, 16) * 0xC31713DB
		}
		if i == 0 {
			term += edgeCS64Adjustment0 * factors[0]
			offset += edgeCS64Adjustment1
		}
		terms = append(terms, term)
		offsets = append(offsets, offset)
	}

	var swapAcc, swapLast, state, acc uint32
	for i := 0; i < len(terms); i += 2 {
		x, y := terms[i], terms[i+1]

		t := bits.RotateLeft32(offsets[i]+x, 16)
		q := t * 0x76F50F34
		swapAcc += bits.RotateLeft32(q, 16)*0xC3EFEA97 + q

		t = bits.RotateLeft32(offsets[i+1]+y, 16)
		q = t * 0x1881CE3C
		swapLast = bits.RotateLeft32(q, 16)*0x35BD1EC9 + q
		swapAcc += swapLast

		state = state*keyA + x
		state = bits.RotateLeft32(state, 16) * 0xCF98B111
		state = bits.RotateLeft32(state, 16) * 0x87085B9F
		state = bits.RotateLeft32(state, 16) * 0x12CEB96D
		state = bits.RotateLeft32(state, 16) * 0x257E1D83
		acc += state

		t = state*keyB + y
		t = bits.RotateLeft32(t, 16) * 0xA27416F5
		t = bits.RotateLeft32(t, 16) * 0xD38396FF
		state = bits.RotateLeft32(bits.RotateLeft32(t, 16)*0x7C932B89, 16) * 0xBFA49F69
		acc += state
	}
	return swapLast ^ state, swapAcc ^ acc
}
