package clock

import (
	"time"

	"github.com/mateusfdl/mmemo/internal/rec"
)

type Clock interface {
	Today() string
}

type System struct{}

func (System) Today() string {
	return time.Now().Format(rec.DateLayout)
}

type Fixed string

func (f Fixed) Today() string {
	return string(f)
}
