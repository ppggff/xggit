package gitread

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"time"
)

// cancelGrace bounds how long a canceled command may hold its pipes, which a
// surviving descendant can keep open after the command itself is killed.
const cancelGrace = 250 * time.Millisecond

// readCommand keeps the SSH stdin channel open after Git's input has ended.
// Thus channel EOF can cancel a silent remote Git process without a remote
// pid file, a second connection, or terminating other multiplexed requests.
//
// It also copies the pipes itself. exec.Cmd applies WaitDelay after a normal
// exit too, so a briefly stalled application would lose a successful result.
type readCommand struct {
	*exec.Cmd
	ctx         context.Context
	pipes       []io.Closer
	copied      chan error
	waited      chan struct{}
	lengthInput bool
	sshContext  context.Context
	input       *os.File
	stopInput   func() bool
	inputDone   chan struct{}
	inputErr    error
}

// StdoutPipe and StdinPipe register the caller's end, so cancellation also
// releases a caller that is still reading or writing before it calls Wait.
func (c *readCommand) StdoutPipe() (io.ReadCloser, error) {
	pipe, err := c.Cmd.StdoutPipe()
	if err == nil {
		c.pipes = append(c.pipes, pipe)
	}
	return pipe, err
}
func (c *readCommand) StdinPipe() (io.WriteCloser, error) {
	pipe, err := c.Cmd.StdinPipe()
	if err == nil {
		c.pipes = append(c.pipes, pipe)
	}
	return pipe, err
}

// startPiped replaces in-memory streams with pipes before starting, leaving
// exec.Cmd no copying of its own to time out.
func (c *readCommand) startPiped() error {
	var child []io.Closer
	var copies []func() error
	defer func() { closeAll(child) }()
	fail := func(err error) error {
		closeAll(c.pipes)
		c.Err = err
		return c.Cmd.Start() // Returns Err after closing its own descriptors.
	}
	if input := c.Stdin; input != nil && !isFile(input) {
		reader, writer, err := os.Pipe()
		if err != nil {
			return fail(err)
		}
		child, c.pipes, c.Stdin = append(child, reader), append(c.pipes, writer), reader
		copies = append(copies, func() error {
			defer writer.Close()
			_, err := io.Copy(writer, input)
			// Git may exit without reading all input; its status is the answer.
			if pathErr := (*fs.PathError)(nil); errors.As(err, &pathErr) && pathErr.Op == "write" {
				return nil
			}
			return err
		})
	}
	for _, stream := range []*io.Writer{&c.Stdout, &c.Stderr} {
		output := *stream
		if output == nil || isFile(output) {
			continue
		}
		reader, writer, err := os.Pipe()
		if err != nil {
			return fail(err)
		}
		child, c.pipes, *stream = append(child, writer), append(c.pipes, reader), writer
		copies = append(copies, func() error {
			defer reader.Close() // A rejected write must also stop the child.
			_, err := io.Copy(output, reader)
			return err
		})
	}
	if err := c.Cmd.Start(); err != nil {
		closeAll(c.pipes)
		return err
	}
	results := make(chan error, len(copies))
	for _, run := range copies {
		go func() { results <- run() }()
	}
	c.copied = make(chan error, 1)
	go func() {
		var first error
		for range copies {
			if err := <-results; first == nil {
				first = err
			}
		}
		c.copied <- first
	}()
	c.waited = make(chan struct{})
	go c.releaseCanceled()
	return nil
}

func closeAll(pipes []io.Closer) {
	for _, pipe := range pipes {
		pipe.Close()
	}
}

func isFile(stream any) bool {
	_, ok := stream.(*os.File)
	return ok
}

// releaseCanceled closes every pipe once the grace period after cancellation,
// which includes the query deadline, has passed. A normal exit never starts it.
func (c *readCommand) releaseCanceled() {
	select {
	case <-c.waited:
		return
	case <-c.ctx.Done():
	}
	timer := time.NewTimer(cancelGrace)
	defer timer.Stop()
	select {
	case <-c.waited:
	case <-timer.C:
		closeAll(c.pipes)
	}
}

func (c *readCommand) Start() error {
	if c.sshContext == nil {
		return c.startPiped()
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	input := c.Stdin
	c.Stdin, c.input = reader, writer
	if err = c.startPiped(); err != nil {
		reader.Close()
		writer.Close()
		return err
	}
	reader.Close()
	c.stopInput = context.AfterFunc(c.sshContext, func() { writer.Close() })
	c.inputDone = make(chan struct{})
	go func() {
		defer close(c.inputDone)
		if c.lengthInput {
			data := []byte(nil)
			if input != nil {
				var err error
				data, err = io.ReadAll(io.LimitReader(input, MaxOutput+1))
				if err != nil {
					c.inputErr = err
					writer.Close()
					return
				}
			}
			if len(data) > MaxOutput {
				c.inputErr = ErrLimit
				writer.Close()
				return
			}
			if c.sshContext.Err() != nil {
				return
			}
			if _, err := fmt.Fprintf(writer, "%d\n", len(data)); err != nil {
				return
			}
			_, _ = writer.Write(data)
			return
		}
		var header [4]byte
		buf := make([]byte, 32<<10)
		total := 0
		for input != nil {
			if c.sshContext.Err() != nil {
				return
			}
			n, err := input.Read(buf)
			if n > 0 {
				total += n
				if total > MaxOutput {
					c.inputErr = ErrLimit
					writer.Close()
					return
				}
				binary.BigEndian.PutUint32(header[:], uint32(n))
				if _, e := writer.Write(header[:]); e != nil {
					return
				}
				if _, e := writer.Write(buf[:n]); e != nil {
					return
				}
			}
			if err != nil {
				if err != io.EOF {
					c.inputErr = err
					writer.Close()
					return
				}
				break
			}
		}
		_, _ = writer.Write([]byte{0, 0, 0, 0})
		// Wait/Cancel owns writer.Close; Git's normal EOF leaves it open.
	}()
	return nil
}
func (c *readCommand) Wait() error {
	err := c.Cmd.Wait()
	if c.stopInput != nil {
		c.stopInput()
	}
	if c.input != nil {
		c.input.Close()
	}
	if c.copied != nil {
		copyErr := <-c.copied
		close(c.waited)
		c.copied = nil
		if errors.Is(copyErr, fs.ErrClosed) && c.ctx.Err() != nil {
			copyErr = c.ctx.Err()
		}
		if err == nil {
			err = copyErr
		}
	}
	// All internal callers supply finite, immutable memory readers. Join before
	// trace.done reads its TeeReader capture; a closed pipe releases backpressure.
	if c.inputDone != nil {
		<-c.inputDone
	}
	if c.inputErr != nil {
		return c.inputErr
	}
	return err
}
func (c *readCommand) Run() error {
	if err := c.Start(); err != nil {
		return err
	}
	return c.Wait()
}
func (c *readCommand) Output() ([]byte, error) {
	if c.Stdout != nil {
		return nil, errors.New("stdout already set")
	}
	var b bytes.Buffer
	c.Stdout = &b
	err := c.Run()
	return b.Bytes(), err
}
