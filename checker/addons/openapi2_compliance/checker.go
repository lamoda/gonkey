package openapi2_compliance

import (
	"encoding/json"
	"errors"
	"strings"

	apierrors "github.com/go-openapi/errors"
	"github.com/go-openapi/loads"
	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/validate"

	"github.com/lamoda/gonkey/v2"
)

type ResponseSchemaChecker struct {
	swagger *spec.Swagger
}

func NewChecker(specLocation string) gonkey.Checker {
	document, err := loads.Spec(specLocation)
	if err != nil {
		return nil
	}
	document, err = document.Expanded()
	if err != nil {
		return nil
	}

	return &ResponseSchemaChecker{
		swagger: document.Spec(),
	}
}

func (c *ResponseSchemaChecker) Check(t *gonkey.Test, result *gonkey.Result) ([]error, error) {
	// decode actual body
	var actual any
	if err := json.Unmarshal([]byte(result.ResponseBody), &actual); err != nil {
		return nil, err
	}

	errs := validateResponseAgainstSwagger(
		t.RequestURL,
		t.Method,
		result.ResponseStatusCode,
		actual,
		c.swagger,
	)

	return errs, nil
}

func validateResponseAgainstSwagger(path, method string, statusCode int, response any, swagger *spec.Swagger) []error {
	var errs []error
	swaggerResponse := findResponse(swagger, path, method, statusCode)
	if swaggerResponse == nil {
		return errs
	}
	err := validate.AgainstSchema(swaggerResponse.Schema, response, strfmt.Default)
	if err != nil {
		if compositeError, ok := errors.AsType[*apierrors.CompositeError](err); ok {
			errs = append(errs, compositeError.Errors...)
		} else {
			errs = append(errs, err)
		}
	}

	return errs
}

func findResponse(swagger *spec.Swagger, testPath, testMethod string, statusCode int) *spec.Response {
	if swagger.SwaggerProps.Paths.Paths == nil {
		return nil
	}
	var operation *spec.Operation
	for path := range swagger.SwaggerProps.Paths.Paths {
		if strings.EqualFold(testPath, swagger.BasePath+path) {
			if operation = methodToOperation(swagger.SwaggerProps.Paths.Paths[path], testMethod); operation != nil {
				break
			}
		}
	}
	if operation == nil {
		return nil
	}
	var swaggerResponse *spec.Response
	if resp, ok := operation.Responses.StatusCodeResponses[statusCode]; ok {
		swaggerResponse = &resp
	} else {
		swaggerResponse = operation.Responses.Default
	}

	return swaggerResponse
}

func methodToOperation(p spec.PathItem, method string) *spec.Operation {
	method = strings.ToUpper(method)
	switch method {
	case "GET":
		return p.Get
	case "PUT":
		return p.Put
	case "POST":
		return p.Post
	case "DELETE":
		return p.Delete
	case "OPTIONS":
		return p.Options
	case "HEAD":
		return p.Head
	case "PATCH":
		return p.Patch
	default:
		return nil
	}
}
