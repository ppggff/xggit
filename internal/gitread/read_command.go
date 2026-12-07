package gitread

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// readCommand keeps the SSH stdin channel open after Git's input has ended.
// Thus channel EOF can cancel a silent remote Git process without a remote
// pid file, a second connection, or terminating other multiplexed requests.
type readCommand struct {
	*exec.Cmd
	lengthInput bool
	sshContext  context.Context
	input       *os.File
	stopInput   func() bool
	inputDone   chan struct{}
	inputErr    error
}

func (c *readCommand) Start() error {
	if c.sshContext == nil {
		return c.Cmd.Start()
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	input := c.Stdin
	c.Stdin, c.input = reader, writer
	if err = c.Cmd.Start(); err != nil {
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
