package amigamusic

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

const pageFrames = 32768
const blockFrames = 4096
const maxFLACBytes = pageFrames*4 + 4096

// pcmBytes is the canonical interleaved little-endian representation used for
// STREAMINFO and track digests, independently of the host's byte order.
func pcmBytes(samples []int16) []byte {
	b := make([]byte, len(samples)*2)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(b[i*2:], uint16(s))
	}
	return b
}

func encodePage(samples []int16, raw []byte) ([]byte, error) {
	n := len(samples) / 2
	if n < 1 || n > pageFrames || len(samples) != 2*n || len(raw) != 4*n {
		return nil, errors.New("invalid stereo PCM page length")
	}
	var dst bytes.Buffer
	if err := writeStereoFLAC(&dst, raw); err != nil {
		return nil, err
	}
	return dst.Bytes(), nil
}

// Prepared pages and standalone extras use the same lossless stereo encoder.
func writeStereoFLAC(dst io.Writer, raw []byte) error {
	n := len(raw) / 4
	enc, err := flac.NewEncoder(dst, &meta.StreamInfo{
		BlockSizeMin: blockFrames, BlockSizeMax: blockFrames, SampleRate: sampleRate,
		NChannels: 2, BitsPerSample: 16, NSamples: uint64(n), MD5sum: md5.Sum(raw),
	})
	if err != nil {
		return err
	}
	for at := 0; at < n; at += blockFrames {
		count := min(blockFrames, n-at)
		f := frame.Frame{Header: frame.Header{HasFixedBlockSize: true, BlockSize: uint16(count), Channels: frame.ChannelsLR, BitsPerSample: 16}}
		for ch := 0; ch < 2; ch++ {
			channel := make([]int32, count)
			for i := range channel {
				channel[i] = int32(int16(binary.LittleEndian.Uint16(raw[4*(at+i)+2*ch:])))
			}
			f.Subframes = append(f.Subframes, &frame.Subframe{SubHeader: frame.SubHeader{Pred: frame.PredVerbatim}, Samples: channel, NSamples: count})
		}
		if err := enc.WriteFrame(&f); err != nil {
			return err
		}
	}
	return enc.Close()
}

// decodePage accepts the bounded stereo profile emitted above. Inspect each
// frame header before asking the codec to allocate and decode its subframes.
func decodePage(b []byte, n int) ([]byte, error) {
	if n < 1 || n > pageFrames || len(b) < 42 || len(b) > maxFLACBytes || !bytes.Equal(b[:8], []byte{'f', 'L', 'a', 'C', 128, 0, 0, 34}) {
		return nil, errors.New("invalid stereo FLAC page")
	}
	stream, err := flac.New(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	info := stream.Info
	if info.SampleRate != sampleRate || info.NChannels != 2 || info.BitsPerSample != 16 || info.NSamples != uint64(n) || info.BlockSizeMax != blockFrames {
		return nil, errors.New("unexpected stereo FLAC STREAMINFO")
	}
	raw := make([]byte, 4*n)
	for at := 0; at < n; at += blockFrames {
		count := min(blockFrames, n-at)
		f, err := stream.Next()
		if err != nil {
			return nil, err
		}
		if !f.HasFixedBlockSize || f.Num != uint64(at/blockFrames) || int(f.BlockSize) != count || f.Channels != frame.ChannelsLR || f.BitsPerSample != 16 || (f.SampleRate != 0 && f.SampleRate != sampleRate) {
			return nil, errors.New("unexpected stereo FLAC frame layout")
		}
		if err := f.Parse(); err != nil {
			return nil, err
		}
		for ch, sub := range f.Subframes {
			if len(sub.Samples) != count {
				return nil, errors.New("invalid stereo FLAC subframe length")
			}
			for i, v := range sub.Samples {
				if v < -32768 || v > 32767 {
					return nil, errors.New("stereo FLAC sample overflow")
				}
				binary.LittleEndian.PutUint16(raw[(at+i)*4+2*ch:], uint16(v))
			}
		}
	}
	if _, err := stream.Next(); err != io.EOF {
		return nil, fmt.Errorf("extra data after stereo FLAC page: %v", err)
	}
	if md5.Sum(raw) != info.MD5sum {
		return nil, errors.New("stereo FLAC PCM digest differs")
	}
	return raw, nil
}
