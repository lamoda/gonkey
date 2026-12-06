module github.com/lamoda/gonkey/v2/_example/mongo

go 1.27

require (
	github.com/lamoda/gonkey/v2 v2.0.0
	github.com/lamoda/gonkey/v2/storage/mongo v1.0.0
	go.mongodb.org/mongo-driver/v2 v2.10.1
)

replace github.com/lamoda/gonkey/v2 => ../..

replace github.com/lamoda/gonkey/v2/storage/mongo => ../../storage/mongo
