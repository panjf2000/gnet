package linkedlist

import (
	"bytes"
	crand "crypto/rand"
	"errors"
	"io"
	"math/rand"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

func TestLinkedListBuffer_Basic(t *testing.T) {
	const maxBlocks = 100
	var (
		llb Buffer
		cum int
		buf bytes.Buffer
	)
	for i := 0; i < maxBlocks; i++ {
		n := rand.Intn(1024) + 128
		cum += n
		data := make([]byte, n)
		_, err := crand.Read(data)
		require.NoError(t, err)
		llb.PushBack(data)
		buf.Write(data)
	}
	require.EqualValues(t, maxBlocks, llb.Len())
	require.EqualValues(t, cum, llb.Buffered())

	bs, err := llb.Peek(cum / 4)
	require.NoError(t, err)
	var p []byte
	for _, b := range bs {
		p = append(p, b...)
	}
	pn := len(p)
	require.EqualValues(t, pn, cum/4)
	require.EqualValues(t, buf.Bytes()[:pn], p)
	tmpA := make([]byte, cum/16)
	tmpB := make([]byte, cum/16)
	_, err = crand.Read(tmpA)
	require.NoError(t, err)
	_, err = crand.Read(tmpB)
	require.NoError(t, err)
	bs, err = llb.PeekWithBytes(cum/4, tmpA, tmpB)
	require.NoError(t, err)
	p = p[:0]
	for _, b := range bs {
		p = append(p, b...)
	}
	pn = len(p)
	require.EqualValues(t, pn, cum/4)
	var tmpBuf bytes.Buffer
	tmpBuf.Write(tmpA)
	tmpBuf.Write(tmpB)
	tmpBuf.Write(buf.Bytes()[:pn-len(tmpA)-len(tmpB)])
	require.EqualValues(t, tmpBuf.Bytes(), p)

	pn, _ = llb.Discard(pn)
	buf.Next(pn)
	p = make([]byte, cum-pn)
	n, err := llb.Read(p)
	require.NoError(t, err)
	require.EqualValues(t, cum-pn, n)
	require.EqualValues(t, buf.Bytes(), p)
	require.True(t, llb.IsEmpty())
}

func TestLinkedListBuffer_ReadFrom(t *testing.T) {
	var llb Buffer
	const dataLen = 4 * 1024
	data := make([]byte, dataLen)
	_, err := crand.Read(data)
	require.NoError(t, err)
	r := bytes.NewReader(data)
	n, err := llb.ReadFrom(r)
	require.NoError(t, err)
	require.EqualValues(t, dataLen, n)
	require.EqualValues(t, dataLen, llb.Buffered())

	llb.Reset()
	const headLen = 256
	head := make([]byte, headLen)
	_, err = crand.Read(head)
	require.NoError(t, err)
	llb.PushBack(head)
	_, err = crand.Read(data)
	require.NoError(t, err)
	r.Reset(data)
	n, err = llb.ReadFrom(r)
	require.NoError(t, err)
	require.EqualValues(t, dataLen, n)
	require.EqualValues(t, headLen+dataLen, llb.Buffered())
	buf := make([]byte, headLen+dataLen)
	var m int
	m, err = llb.Read(buf)
	require.NoError(t, err)
	require.EqualValues(t, headLen+dataLen, m)
	require.EqualValues(t, append(head, data...), buf)
	require.True(t, llb.IsEmpty())
}

// dataErrReader returns all of its data together with err in a single Read.
type dataErrReader struct {
	data []byte
	err  error
}

func (r *dataErrReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) == 0 {
		return n, r.err
	}
	return n, nil
}

func TestLinkedListBuffer_ReadFromDataWithError(t *testing.T) {
	var llb Buffer
	data := make([]byte, 300)
	_, err := crand.Read(data)
	require.NoError(t, err)

	// iotest.DataErrReader returns the last chunk of data together with io.EOF,
	// which io.Reader allows.
	n, err := llb.ReadFrom(iotest.DataErrReader(bytes.NewReader(data)))
	require.NoError(t, err)
	require.EqualValues(t, len(data), n)
	require.EqualValues(t, len(data), llb.Buffered())
	buf := make([]byte, len(data))
	m, err := llb.Read(buf)
	require.NoError(t, err)
	require.EqualValues(t, len(data), m)
	require.EqualValues(t, data, buf)
	require.True(t, llb.IsEmpty())

	// Data returned together with an error other than io.EOF must be kept too.
	errRead := errors.New("read failed")
	n, err = llb.ReadFrom(&dataErrReader{data: data, err: errRead})
	require.ErrorIs(t, err, errRead)
	require.EqualValues(t, len(data), n)
	require.EqualValues(t, len(data), llb.Buffered())
	m, err = llb.Read(buf)
	require.NoError(t, err)
	require.EqualValues(t, len(data), m)
	require.EqualValues(t, data, buf)
	require.True(t, llb.IsEmpty())

	// Reads that return no data must not add empty nodes.
	n, err = llb.ReadFrom(&emptyReadsReader{empty: 3})
	require.NoError(t, err)
	require.Zero(t, n)
	require.Zero(t, llb.Len())
	require.True(t, llb.IsEmpty())
}

// emptyReadsReader returns (0, nil) for the first empty reads and io.EOF after.
type emptyReadsReader struct {
	empty int
}

func (r *emptyReadsReader) Read([]byte) (int, error) {
	if r.empty == 0 {
		return 0, io.EOF
	}
	r.empty--
	return 0, nil
}

func TestLinkedListBuffer_WriteTo(t *testing.T) {
	const maxBlocks = 20
	var (
		llb Buffer
		cum int
		buf bytes.Buffer
	)
	for i := 0; i < maxBlocks; i++ {
		n := rand.Intn(1024) + 128
		cum += n
		data := make([]byte, n)
		_, err := crand.Read(data)
		require.NoError(t, err)
		llb.PushBack(data)
		buf.Write(data)
	}
	require.EqualValues(t, maxBlocks, llb.Len())
	require.EqualValues(t, cum, llb.Buffered())

	newBuf := bytes.NewBuffer(nil)
	n, err := llb.WriteTo(newBuf)
	require.NoError(t, err)
	require.EqualValues(t, cum, n)
	require.EqualValues(t, buf.Bytes(), newBuf.Bytes())

	llb.Reset()
	buf.Reset()
	newBuf.Reset()
	cum = 0
	for i := 0; i < maxBlocks; i++ {
		n := rand.Intn(1024) + 128
		cum += n
		data := make([]byte, n)
		_, err := crand.Read(data)
		require.NoError(t, err)
		llb.PushBack(data)
		buf.Write(data)
	}
	require.EqualValues(t, maxBlocks, llb.Len())
	require.EqualValues(t, cum, llb.Buffered())

	var discarded int
	discarded, err = llb.Discard(cum / 2)
	require.NoError(t, err)
	buf.Next(discarded)
	n, err = llb.WriteTo(newBuf)
	require.NoError(t, err)
	require.EqualValues(t, cum-discarded, n)
	require.EqualValues(t, buf.Bytes(), newBuf.Bytes())
	llb.Reset()
	buf.Reset()
	newBuf.Reset()
}
