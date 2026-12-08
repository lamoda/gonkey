package parser

type FixtureFileParser interface {
	Parse(ctx *Context, filename string) (*Fixture, error)
	Copy(parser *fileParser) FixtureFileParser
}

func GetParser(_ string) FixtureFileParser {
	return &redisYamlParser{}
}
