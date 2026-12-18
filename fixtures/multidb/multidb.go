package multidb

import (
	"fmt"

	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/variables"
)

type LoaderByMap struct {
	loaders map[string]fixtures.Loader
}

func New(loaders map[string]fixtures.Loader) *LoaderByMap {
	return &LoaderByMap{
		loaders: loaders,
	}
}

func (l *LoaderByMap) Load(fixturesList models.FixturesMultiDb) error {
	return l.LoadWithVariables(fixturesList, nil)
}
func (l *LoaderByMap) LoadWithVariables(fixturesList models.FixturesMultiDb, vars *variables.Variables) error {
	for _, fixture := range fixturesList {
		loader, ok := l.loaders[fixture.DbName]
		if !ok {
			return fmt.Errorf("loader %s not exists", fixture.DbName)
		}

		if err := fixtures.LoadWithVariables(loader, fixture.Files, vars); err != nil {
			return err
		}
	}

	return nil
}
