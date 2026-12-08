package parser

type FixtureFileParser interface {
	Parse(ctx *Context, filename string) (*Fixture, error)
	Copy(parser *fileParser) FixtureFileParser
}

func GetParser(format string) FixtureFileParser {
	return &redisYamlParser{}
}
