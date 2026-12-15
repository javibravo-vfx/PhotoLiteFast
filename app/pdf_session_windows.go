//go:build windows

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
)

// A lazy, isolated worker for one open document. Only the UI owns activePDF;
// the gate serializes wire requests, so page images cannot interleave.
var activePDF, parallelPDF *pdfSession
var pendingPDFPage = -1
var pdfDirection = 1
var errPDFSuperseded = errors.New("PDF page request superseded")

type pdfSession struct {
	path   string
	wanted atomic.Int32
	ctx    context.Context
	cancel context.CancelFunc
	gate   chan struct{}
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
}

func newPDFSession(path string) *pdfSession {
	ctx, cancel := context.WithCancel(context.Background())
	s := &pdfSession{path: path, ctx: ctx, cancel: cancel, gate: make(chan struct{}, 1)}
	s.gate <- struct{}{}
	go func() {
		<-ctx.Done()
		<-s.gate
		s.stop()
		s.gate <- struct{}{}
	}()
	return s
}

func (s *pdfSession) stop() {
	if s.cmd == nil {
		return
	}
	_ = s.in.Close()
	_ = s.cmd.Process.Kill()
	_ = s.cmd.Wait()
	s.cmd, s.in, s.out = nil, nil, nil
}

func (s *pdfSession) start() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(s.ctx, filepath.Join(filepath.Dir(exe), "PhotoLiteFastPDFium.exe"), "--session", s.path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		_ = in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		_ = in.Close()
		_ = out.Close()
		return err
	}
	s.cmd, s.in, s.out = cmd, in, bufio.NewReaderSize(out, 64*1024)
	return nil
}

func (s *pdfSession) render(ctx context.Context, q request, limit, maxW, maxH int) (*pixels, error) {
	return s.renderInternal(ctx, q, limit, maxW, maxH, false)
}

func (s *pdfSession) renderInternal(ctx context.Context, q request, limit, maxW, maxH int, viewer bool) (p *pixels, err error) {
	if q.path != s.path {
		return nil, errors.New("PDF session path mismatch")
	}
	select {
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.gate:
	}
	defer func() { s.gate <- struct{}{} }()
	if s.ctx.Err() != nil {
		return nil, s.ctx.Err()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if viewer {
		d := q.pdfPage - int(s.wanted.Load())
		if d < -4 || d > 4 || (q.full && d != 0) {
			return nil, errPDFSuperseded
		}
	}
	if s.cmd == nil {
		if err = s.start(); err != nil {
			return nil, err
		}
	}
	cmd := s.cmd
	// Timeouts or file switches interrupt a blocked pipe; ordinary page
	// changes do not cancel the session or throw away an adjacent render.
	stop := context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })
	defer func() {
		if !stop() || err != nil {
			s.stop()
		}
	}()
	w, h := pdfRenderBounds(q.full, limit, maxW, maxH)
	if _, err = fmt.Fprintf(s.in, "%d %d %d %d\n", q.pdfPage, pdfFullLimit, w, h); err != nil {
		return nil, err
	}
	header, e := s.out.ReadSlice('\n')
	if e != nil {
		return nil, e
	}
	if strings.HasPrefix(string(header), "ERR ") {
		return nil, errors.New(strings.TrimSpace(string(header[4:])))
	}
	var count, ow, oh, rw, rh int
	if n, e := fmt.Sscanf(string(header), "OK %d %d %d %d %d", &count, &ow, &oh, &rw, &rh); e != nil || n != 5 ||
		count < 1 || q.pdfPage < 0 || q.pdfPage >= count || ow < 1 || oh < 1 || ow > pdfFullLimit || oh > pdfFullLimit ||
		rw < 1 || rh < 1 || rw > w || rh > h {
		return nil, errors.New("invalid PDF session page metadata")
	}
	data := make([]byte, rw*rh*4)
	if _, err = io.ReadFull(s.out, data); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return sdrPixels(q, &pixels{w: rw, h: rh, origW: ow, origH: oh, pdfCount: count, data: data, fileSize: -1}), nil
}

func (s *pdfSession) decode(ctx context.Context, q request, limit, maxW, maxH int) (*pixels, string) {
	return s.decodeInternal(ctx, q, limit, maxW, maxH, false)
}

func (s *pdfSession) decodeInternal(ctx context.Context, q request, limit, maxW, maxH int, viewer bool) (*pixels, string) {
	if s != nil {
		p, err := s.renderInternal(ctx, q, limit, maxW, maxH, viewer)
		if errors.Is(err, errPDFSuperseded) {
			return nil, errPDFSuperseded.Error()
		}
		if err == nil {
			return p, ""
		}
		if ctx.Err() != nil {
			return nil, ctx.Err().Error()
		}
		if s.ctx.Err() != nil {
			return nil, s.ctx.Err().Error()
		}
	}
	// A missing/incompatible helper or an unusual PDF can still be rendered
	// by the one-shot PDFium or Windows-native fallback.
	return pdfDecodeDetailed(ctx, q, limit, maxW, maxH)
}

func closeActivePDF() {
	pendingPDFPage = -1
	if parallelPDF != nil {
		parallelPDF.cancel()
		parallelPDF = nil
	}
	if activePDF != nil {
		activePDF.cancel()
		activePDF = nil
	}
}
