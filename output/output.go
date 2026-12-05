package output

import (
	"github.com/lamoda/gonkey/v2/models"
)

type OutputInterface interface {
	Process(models.TestInterface, *models.Result) error
}
