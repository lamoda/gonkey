module github.com/lamoda/gonkey/v2/_example

go 1.27

require (
	github.com/lamoda/gonkey/v2 v2.0.0
	gopkg.in/DATA-DOG/go-sqlmock.v1 v1.3.0
)

require go.yaml.in/yaml/v4 v4.0.0 // indirect

replace github.com/lamoda/gonkey/v2 => ./..
