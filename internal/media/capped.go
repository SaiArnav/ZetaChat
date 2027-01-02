package media

import (
	"errors"
	"io"
	"os"
)

// ErrMore is what a download ends with that is larger than it should be.
var ErrMore = errors.New("the file is larger than announced, so it was not saved")

// Capped is a file that takes no byte beyond a limit.
type Capped struct {
	*os.File
	at, most int64
}

func NewCapped(f *os.File, most int64) *Capped { return &Capped{File: f, most: most} }

func (c *Capped) Write(b []byte) (int, error) {
	if c.at+int64(len(b)) > c.most {
		return 0, ErrMore
	}
	n, err := c.File.Write(b)
	c.at += int64(n)
	return n, err
}

func (c *Capped) WriteAt(b []byte, off int64) (int, error) {
	if off+int64(len(b)) > c.most {
		return 0, ErrMore
	}
	return c.File.WriteAt(b, off)
}

func (c *Capped) Read(b []byte) (int, error) {
	n, err := c.File.Read(b)
	c.at += int64(n)
	return n, err
}

func (c *Capped) Seek(off int64, whence int) (n int64, err error) {
	c.at, err = c.File.Seek(off, whence)
	return c.at, err
}

// ReadFrom and WriteString of the file itself would go around the limit.
func (c *Capped) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{c}, r)
}

func (c *Capped) WriteString(s string) (int, error) { return c.Write([]byte(s)) }
