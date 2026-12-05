package testloader

import (
	"github.com/lamoda/gonkey/v2/models"
)

type LoaderInterface interface {
	Load() ([]models.TestInterface, error)
}
