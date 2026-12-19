package mocks

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"

	"github.com/lamoda/gonkey/v2/compare"
	"github.com/lamoda/gonkey/v2/internal/eventually"
)

type Loader struct {
	mocks *Mocks
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	}

	return 0, false
}

func NewLoader(mocks *Mocks) *Loader {
	return &Loader{
		mocks: mocks,
	}
}

func (l *Loader) Load(mocksDefinition map[string]any) error {
	return l.LoadWithSettings(mocksDefinition, nil)
}

// LoadWithSettings configures the mock definitions and the default delay for all services.
func (l *Loader) LoadWithSettings(mocksDefinition, settings map[string]any) error {
	delay, err := loadGlobalDelay(settings)
	if err != nil {
		return fmt.Errorf("mockSettings: %w", err)
	}

	definitions := make(map[string]*Definition, len(mocksDefinition))
	for serviceName, definition := range mocksDefinition {
		if l.mocks.Service(serviceName) == nil {
			return fmt.Errorf("service mock not defined: %s", serviceName)
		}
		def, err := l.loadDefinition("$", definition)
		if err != nil {
			return fmt.Errorf("unable to load Definition for %s: %v", serviceName, err)
		}
		definitions[serviceName] = def
	}
	for serviceName, service := range l.mocks.mocks {
		service.configure(definitions[serviceName], delay)
	}
	return nil
}

func (l *Loader) loadDefinition(path string, rawDef any) (*Definition, error) {
	def, ok := rawDef.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("at path %s: Definition must be key-values", path)
	}

	// load request constraints
	var requestConstraints []verifier
	if constraints, ok := def["requestConstraints"]; ok {
		constraints, ok := constraints.([]any)
		if !ok || len(constraints) == 0 {
			return nil, fmt.Errorf("at path %s: `requestConstraints` requires array", path)
		}
		requestConstraints = make([]verifier, len(constraints))
		for i, c := range constraints {
			constraint, err := l.loadConstraint(c)
			if err != nil {
				return nil, fmt.Errorf("at path %s: unable to load constraint %d: %v", path, i+1, err)
			}
			requestConstraints[i] = constraint
		}
	}

	variablesToSet, err := l.loadVariablesToSet(path, def)
	if err != nil {
		return nil, err
	}

	ak := []string{
		"requestConstraints",
		"strategy",
		"calls",
		"eventually",
		"variablesToSet",
	}

	// load reply strategy
	var strategyName string
	s, ok := def["strategy"]
	if ok {
		strategyName, ok = s.(string)
	}
	if !ok {
		return nil, fmt.Errorf("at path %s: requires `strategy` key on root level", path)
	}
	replyStrategy, err := l.loadStrategy(path+"."+strategyName, strategyName, def, &ak)
	if err != nil {
		return nil, err
	}

	callsConstraint := CallsNoConstraint
	if v, ok := def["calls"]; ok {
		if value, ok := toInt(v); ok {
			callsConstraint = value
		}
	}

	if err := validateMapKeys(def, ak...); err != nil {
		return nil, err
	}

	definition := NewDefinition(path, requestConstraints, replyStrategy, callsConstraint)
	definition.strategyName = strategyName
	definition.policy, err = mockPolicy(def)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	definition.variablesToSet = variablesToSet
	return definition, nil
}

func (l *Loader) loadVariablesToSet(path string, def map[string]any) ([]*variableExtractor, error) {
	rawVars, ok := def["variablesToSet"]
	if !ok {
		return nil, nil
	}
	varsMap, ok := rawVars.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("at path %s: `variablesToSet` requires map", path)
	}

	extractors := make([]*variableExtractor, 0, len(varsMap))
	for name, rawSpec := range varsMap {
		var tmpl, fromCall string
		switch spec := rawSpec.(type) {
		case string:
			tmpl = spec
		case map[string]any:
			if err := validateMapKeys(spec, "template", "fromCall"); err != nil {
				return nil, fmt.Errorf("at path %s: unable to load variable %s: %v", path, name, err)
			}
			tmplValue, ok := spec["template"].(string)
			if !ok {
				return nil, fmt.Errorf("at path %s: variable %s requires `template` string key", path, name)
			}
			tmpl = tmplValue
			if f, ok := spec["fromCall"]; ok {
				fromCall, ok = f.(string)
				if !ok {
					return nil, fmt.Errorf("at path %s: variable %s: `fromCall` must be string", path, name)
				}
			}
		default:
			return nil, fmt.Errorf("at path %s: variable %s must be a template string or a map", path, name)
		}

		extractor, err := newVariableExtractor(name, tmpl, fromCall)
		if err != nil {
			return nil, fmt.Errorf("at path %s: %v", path, err)
		}
		extractors = append(extractors, extractor)
	}
	return extractors, nil
}

func (l *Loader) loadStrategy(path, strategyName string, definition map[string]any, ak *[]string) (ReplyStrategy, error) {
	switch strategyName {
	case "nop":
		return &nopReply{}, nil
	case "uriVary":
		*ak = append(*ak, "basePath", "uris")
		return l.loadUriVaryStrategy(path, definition)
	case "methodVary":
		*ak = append(*ak, "methods")
		return l.loadMethodVaryStrategy(path, definition)
	case "file":
		*ak = append(*ak, "filename", "statusCode", "headers", "overrideParams")
		return l.loadFileStrategy(path, definition)
	case "constant":
		*ak = append(*ak, "body", "statusCode", "headers")
		_, hasStatus := toInt(definition["statusCode"])
		return l.loadConstantStrategy(definition, !hasStatus)
	case "delay":
		*ak = append(*ak, "duration", "body", "statusCode", "headers")
		return l.loadDelayStrategy(path, definition, false)
	case "randomDelay":
		*ak = append(*ak, "delayDistribution", "body", "statusCode", "headers")
		return l.loadDelayStrategy(path, definition, true)
	case "chunkedDribbleDelay":
		*ak = append(*ak, "numberOfChunks", "totalDuration", "body", "statusCode", "headers")
		return l.loadChunkedDelayStrategy(path, definition)
	case "template":
		*ak = append(*ak, "body", "statusCode", "headers")
		return l.loadTemplateStrategy(path, definition)
	case "sequence":
		*ak = append(*ak, "sequence")
		return l.loadSequenceStrategy(path, definition)
	case "basedOnRequest":
		*ak = append(*ak, "basePath", "uris")
		return l.loadBasedOnRequestStrategy(path, definition)
	case "dropRequest":
		return l.loadDropRequestStrategy(path, definition)
	default:
		return nil, fmt.Errorf("unknown strategy: %s", strategyName)
	}
}

func (l *Loader) loadUriVaryStrategy(path string, def map[string]any) (ReplyStrategy, error) {
	var basePath string
	if b, ok := def["basePath"]; ok {
		basePath = b.(string)
	}
	var uris map[string]*Definition
	if u, ok := def["uris"]; ok {
		urisMap, ok := u.(map[string]any)
		if !ok {
			return nil, errors.New("`uriVary` requires map under `uris` key")
		}
		uris = make(map[string]*Definition, len(urisMap))
		for uri, v := range urisMap {
			def, err := l.loadDefinition(path+"."+uri, v)
			if err != nil {
				return nil, err
			}
			uris[uri] = def
		}
	}
	return NewUriVaryReply(basePath, uris), nil
}

func (l *Loader) loadMethodVaryStrategy(path string, def map[string]any) (ReplyStrategy, error) {
	var methods map[string]*Definition
	if u, ok := def["methods"]; ok {
		methodsMap, ok := u.(map[string]any)
		if !ok {
			return nil, errors.New("`methodVary` requires map under `methods` key")
		}
		methods = make(map[string]*Definition, len(methodsMap))
		for method, v := range methodsMap {
			def, err := l.loadDefinition(path+"."+method, v)
			if err != nil {
				return nil, err
			}
			methods[method] = def
		}
	}
	return NewMethodVaryReply(methods), nil
}

func (l *Loader) loadFileStrategy(path string, def map[string]any) (ReplyStrategy, error) {
	f, ok := def["filename"]
	if !ok {
		return nil, errors.New("`file` requires `filename` key")
	}

	filename, ok := f.(string)
	if !ok {
		return nil, errors.New("`filename` must be string")
	}

	var overrides map[string]any
	if raw, exists := def["overrideParams"]; exists {
		overrides, ok = raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("at path %s: `overrideParams` must be a map", path)
		}
	}

	statusCode := http.StatusOK
	if c, ok := def["statusCode"]; ok {
		if n, ok := toInt(c); ok {
			statusCode = n
		}
	}

	headers, err := l.loadHeaders(def)
	if err != nil {
		return nil, err
	}
	return newFileReply(filename, statusCode, headers, overrides)
}

func (l *Loader) loadConstantStrategy(def map[string]any, requireBody bool) (*constantReply, error) {
	var body string
	if rawBody, exists := def["body"]; exists {
		var ok bool
		body, ok = rawBody.(string)
		if !ok {
			return nil, errors.New("`body` must be string")
		}
	} else if requireBody {
		return nil, errors.New("`constant` requires `body` key")
	}
	statusCode := http.StatusOK
	if c, ok := def["statusCode"]; ok {
		if n, ok := toInt(c); ok {
			statusCode = n
		}
	}
	headers, err := l.loadHeaders(def)
	if err != nil {
		return nil, err
	}
	return &constantReply{replyBody: []byte(body), statusCode: statusCode, headers: headers}, nil
}

func (l *Loader) loadDropRequestStrategy(path string, def map[string]any) (ReplyStrategy, error) {
	return NewDropRequestReply(), nil
}

func (l *Loader) loadTemplateStrategy(path string, def map[string]any) (ReplyStrategy, error) {
	c, ok := def["body"]
	if !ok {
		return nil, errors.New("`template` requires `body` key")
	}
	body, ok := c.(string)
	if !ok {
		return nil, errors.New("`body` must be string")
	}
	statusCode := http.StatusOK
	if c, ok := def["statusCode"]; ok {
		if n, ok := toInt(c); ok {
			statusCode = n
		}
	}
	headers, err := l.loadHeaders(def)
	if err != nil {
		return nil, err
	}
	return newTemplateReply(body, statusCode, headers)
}

func (l *Loader) loadSequenceStrategy(path string, def map[string]any) (ReplyStrategy, error) {
	if _, ok := def["sequence"]; !ok {
		return nil, errors.New("`sequence` requires `sequence` key")
	}
	seqSlice, ok := def["sequence"].([]any)
	if !ok {
		return nil, errors.New("`sequence` must be a list")
	}
	strategies := make([]*Definition, len(seqSlice))
	for i, v := range seqSlice {
		def, err := l.loadDefinition(path+"."+strconv.Itoa(i), v)
		if err != nil {
			return nil, err
		}
		strategies[i] = def
	}
	return NewSequentialReply(strategies), nil
}

func (l *Loader) loadBasedOnRequestStrategy(path string, def map[string]any) (ReplyStrategy, error) {
	var uris []*Definition
	if u, ok := def["uris"]; ok {
		urisList, ok := u.([]any)
		if !ok {
			return nil, errors.New("`basedOnRequest` requires list under `uris` key")
		}
		uris = make([]*Definition, 0, len(urisList))
		for i, v := range urisList {
			v, ok := v.(map[string]any)
			if !ok {
				return nil, errors.New("`uris` list item must be a map")
			}
			def, err := l.loadDefinition(path+"."+strconv.Itoa(i), v)
			if err != nil {
				return nil, err
			}
			uris = append(uris, def)
		}
	}
	return newBasedOnRequestReply(uris), nil
}

func (l *Loader) loadHeaders(def map[string]any) (map[string]string, error) {
	var headers map[string]string
	if h, ok := def["headers"]; ok {
		hMap, ok := h.(map[string]any)
		if !ok {
			return nil, errors.New("`headers` must be a map")
		}
		headers = make(map[string]string, len(hMap))
		for key, v := range hMap {
			value, ok := v.(string)
			if !ok {
				return nil, errors.New("`headers` requires string values")
			}
			headers[key] = value
		}
	}
	return headers, nil
}

func (l *Loader) loadConstraint(definition any) (verifier, error) {
	def, ok := definition.(map[string]any)
	if !ok {
		return nil, errors.New("must be map")
	}
	if _, ok := def["kind"]; !ok {
		return nil, errors.New("requires `kind` key")
	}
	kind, ok := def["kind"].(string)
	if !ok {
		return nil, errors.New("`kind` must be string")
	}
	ak := []string{"kind"}
	c, err := l.loadConstraintOfKind(kind, def, &ak)
	if err != nil {
		return nil, err
	}
	if err := validateMapKeys(def, ak...); err != nil {
		return nil, err
	}
	return c, nil
}

func (l *Loader) loadConstraintOfKind(kind string, def map[string]any, ak *[]string) (verifier, error) {
	switch kind {
	case "nop":
		return &nopConstraint{}, nil
	case "bodyMatchesJSON":
		*ak = append(*ak, "body", "comparisonParams")
		return l.loadBodyMatchesJSONConstraint(def)
	case "bodyJSONFieldMatchesJSON":
		*ak = append(*ak, "path", "value", "comparisonParams")
		return l.loadBodyJSONFieldMatchesJSONConstraint(def)
	case "queryMatches":
		*ak = append(*ak, "expectedQuery")
		return l.loadQueryMatchesConstraint(def)
	case "queryMatchesRegexp":
		*ak = append(*ak, "expectedQuery")
		return l.loadQueryMatchesRegexpConstraint(def)
	case "methodIsGET":
		return &methodConstraint{method: "GET"}, nil
	case "methodIsPOST":
		return &methodConstraint{method: "POST"}, nil
	case "methodIs":
		*ak = append(*ak, "method")
		return l.loadMethodIsConstraint(def)
	case "headerIs":
		*ak = append(*ak, "header", "value", "regexp")
		return l.loadHeaderIsConstraint(def)
	case "bodyMatchesText":
		*ak = append(*ak, "body", "regexp")
		return l.loadBodyMatchesTextConstraint(def)
	case "pathMatches":
		*ak = append(*ak, "path", "regexp")
		return l.loadPathMatchesConstraint(def)
	case "bodyMatchesXML":
		*ak = append(*ak, "body", "comparisonParams")
		return l.loadBodyMatchesXMLConstraint(def)
	default:
		return nil, fmt.Errorf("unknown constraint: %s", kind)
	}
}

func readCompareParams(def map[string]any) (compare.Params, error) {
	params := compare.Params{
		IgnoreArraysOrdering: true,
	}

	p, ok := def["comparisonParams"]
	if !ok {
		return params, nil
	}

	values, ok := p.(map[string]any)
	if !ok {
		return params, errors.New("`comparisonParams` can't be parsed")
	}

	mapping := map[string]*bool{
		"ignoreValues":         &params.IgnoreValues,
		"ignoreArraysOrdering": &params.IgnoreArraysOrdering,
		"disallowExtraFields":  &params.DisallowExtraFields,
	}

	for key, val := range values {
		bval, ok := val.(bool)
		if !ok {
			return params, errors.New("`comparisonParams` has non-bool values")
		}

		if pbval, ok := mapping[key]; ok {
			*pbval = bval
		}

	}
	return params, nil
}

func (l *Loader) loadBodyMatchesJSONConstraint(def map[string]any) (verifier, error) {
	c, ok := def["body"]
	if !ok {
		return nil, errors.New("`bodyMatchesJSON` requires `body` key")
	}
	body, ok := c.(string)
	if !ok {
		return nil, errors.New("`body` must be string")
	}

	params, err := readCompareParams(def)
	if err != nil {
		return nil, err
	}

	return newBodyMatchesJSONConstraint(body, params)
}

func (l *Loader) loadBodyJSONFieldMatchesJSONConstraint(def map[string]any) (verifier, error) {
	c, ok := def["path"]
	if !ok {
		return nil, errors.New("`bodyJSONFieldMatchesJSON` requires `path` key")
	}
	path, ok := c.(string)
	if !ok {
		return nil, errors.New("`path` must be string")
	}

	c, ok = def["value"]
	if !ok {
		return nil, errors.New("`bodyJSONFieldMatchesJSON` requires `value` key")
	}
	value, ok := c.(string)
	if !ok {
		return nil, errors.New("`value` must be string")
	}

	params, err := readCompareParams(def)
	if err != nil {
		return nil, err
	}

	return newBodyJSONFieldMatchesJSONConstraint(path, value, params)
}

func (l *Loader) loadBodyMatchesXMLConstraint(def map[string]any) (verifier, error) {
	c, ok := def["body"]
	if !ok {
		return nil, errors.New("`bodyMatchesXML` requires `body` key")
	}
	body, ok := c.(string)
	if !ok {
		return nil, errors.New("`body` must be string")
	}

	params, err := readCompareParams(def)
	if err != nil {
		return nil, err
	}

	return newBodyMatchesXMLConstraint(body, params)
}

func (l *Loader) loadPathMatchesConstraint(def map[string]any) (verifier, error) {
	var pathStr, regexpStr string
	if path, ok := def["path"]; ok {
		pathStr, ok = path.(string)
		if !ok {
			return nil, errors.New("`path` must be string")
		}
	}
	if regexp, ok := def["regexp"]; ok {
		regexpStr, ok = regexp.(string)
		if !ok || regexp == "" {
			return nil, errors.New("`regexp` must be string")
		}
	}
	return newPathConstraint(pathStr, regexpStr)
}

func (l *Loader) loadQueryMatchesConstraint(def map[string]any) (verifier, error) {
	c, ok := def["expectedQuery"]
	if !ok {
		return nil, errors.New("`queryMatches` requires `expectedQuery` key")
	}
	query, ok := c.(string)
	if !ok {
		return nil, errors.New("`expectedQuery` must be string")
	}
	return newQueryConstraint(query)
}

func (l *Loader) loadQueryMatchesRegexpConstraint(def map[string]any) (verifier, error) {
	c, ok := def["expectedQuery"]
	if !ok {
		return nil, errors.New("`queryMatchesRegexp` requires `expectedQuery` key")
	}
	query, ok := c.(string)
	if !ok {
		return nil, errors.New("`expectedQuery` must be string")
	}
	return newQueryRegexpConstraint(query)
}

func (l *Loader) loadMethodIsConstraint(def map[string]any) (verifier, error) {
	c, ok := def["method"]
	if !ok {
		return nil, errors.New("`methodIs` requires `method` key")
	}
	method, ok := c.(string)
	if !ok || method == "" {
		return nil, errors.New("`method` must be string")
	}
	return &methodConstraint{method: method}, nil
}

func (l *Loader) loadHeaderIsConstraint(def map[string]any) (verifier, error) {
	c, ok := def["header"]
	if !ok {
		return nil, errors.New("`headerIs` requires `header` key")
	}
	header, ok := c.(string)
	if !ok || header == "" {
		return nil, errors.New("`header` must be string")
	}
	var valueStr, regexpStr string
	if value, ok := def["value"]; ok {
		valueStr, ok = value.(string)
		if !ok {
			return nil, errors.New("`value` must be string")
		}
	}
	if regexp, ok := def["regexp"]; ok {
		regexpStr, ok = regexp.(string)
		if !ok || regexp == "" {
			return nil, errors.New("`regexp` must be string")
		}
	}
	return newHeaderConstraint(header, valueStr, regexpStr)
}

func (l *Loader) loadBodyMatchesTextConstraint(def map[string]any) (verifier, error) {
	var bodyStr, regexpStr string
	if body, ok := def["body"]; ok {
		bodyStr, ok = body.(string)
		if !ok {
			return nil, errors.New("`body` must be string")
		}
	}
	if regexp, ok := def["regexp"]; ok {
		regexpStr, ok = regexp.(string)
		if !ok {
			return nil, errors.New("`regexp` must be string")
		}
	}
	return newBodyMatchesTextConstraint(bodyStr, regexpStr)
}

func validateMapKeys(m map[string]any, allowedKeys ...string) error {
	for k := range m {
		found := slices.Contains(allowedKeys, k)
		if !found {
			return fmt.Errorf("unexpected key %s (expecting %v)", k, allowedKeys)
		}
	}
	return nil
}

func mockPolicy(def map[string]any) (*eventually.Policy, error) {
	raw, ok := def["eventually"]
	if !ok {
		return nil, nil
	}
	calls, _ := toInt(def["calls"])
	if calls <= 0 {
		return nil, errors.New("eventually requires positive calls")
	}
	fields, _ := raw.(map[string]any)
	return eventually.Parse(fields)
}

// ValidateEventually checks policies on a definition and its strategy children.
func ValidateEventually(raw any, retry bool) error {
	enabled, err := HasCallPolicy(raw)
	if err != nil {
		return err
	}
	if enabled && retry {
		return errors.New("retry and eventually cannot be combined")
	}
	return nil
}

// HasCallPolicy validates a definition tree and reports whether it needs a running mock.
func HasCallPolicy(raw any) (bool, error) {
	def, _ := raw.(map[string]any)
	policy, err := mockPolicy(def)
	if err != nil {
		return false, err
	}
	enabled := policy != nil
	for _, key := range []string{"uris", "sequence", "methods"} {
		var children []any
		switch nested := def[key].(type) {
		case map[string]any:
			children = slices.Collect(maps.Values(nested))
		case []any:
			children = nested
		}
		for _, child := range children {
			active, err := HasCallPolicy(child)
			if err != nil {
				return false, err
			}
			enabled = enabled || active
		}
	}
	return enabled, nil
}
