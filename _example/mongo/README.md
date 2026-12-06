# MongoDB fixture loader example

This example runs a small Gonkey integration check against a MongoDB instance.
The test loads `fixtures/users.yaml` through `storage/mongo`, calls the test
HTTP handler, and checks the returned documents.

Run the check from this directory:

```sh
make test
```

The target starts MongoDB with Docker Compose, runs the Go test, and removes
the MongoDB container when the test finishes. MongoDB is exposed on
`localhost:27027`. To use another address, set `MONGO_URI` when running the Go
test directly.
