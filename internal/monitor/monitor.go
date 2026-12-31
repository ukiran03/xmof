package monitor

import (
	"os"

	"github.com/ukiran03/xmof/internal/model"
)

var readFile = os.ReadFile

type Poller interface {
	Poll() (model.Reading, error)
}
