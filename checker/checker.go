package checker

import "github.com/lamoda/gonkey/v2/models"

type CheckerInterface interface {
	Check(*models.Test, *models.Result) ([]error, error)
}
