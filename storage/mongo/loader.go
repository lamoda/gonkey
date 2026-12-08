package mongo

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/lamoda/gonkey/v2/internal/yamlcompat"
)

type FixtureClient interface {
	Truncate(database string, collection string) error
	InsertDocuments(database string, collection string, documents []map[string]any) ([]map[string]any, error)
}

type Loader struct {
	client   FixtureClient
	location string
	debug    bool
}

type document map[string]any

type collection []document

type documentsDict map[string]document

type fixture struct {
	Inherits    []string
	Collections yamlcompat.MapSlice
	Templates   yamlcompat.MapSlice
}

type loadedCollection struct {
	name      collectionName
	documents collection
}

type collectionName struct {
	name     string
	database string
}

func newCollectionName(source string) collectionName {
	parts := strings.SplitN(source, ".", 2)

	if len(parts) == 1 {
		parts = append(parts, parts[0])
		parts[0] = "public"
	} else if parts[0] == "" {
		parts[0] = "public"
	}

	cn := collectionName{database: parts[0], name: parts[1]}

	return cn
}

func (t *collectionName) getFullName() string {
	return fmt.Sprintf("%q.%q", t.database, t.name)
}

type loadContext struct {
	files          []string
	collections    []loadedCollection
	refsDefinition documentsDict
	refsInserted   documentsDict
}

func NewLoader(client FixtureClient, location string, debug bool) *Loader {
	return &Loader{client: client, location: location, debug: debug}
}

func (f *Loader) Load(names []string) error {
	ctx := loadContext{
		refsDefinition: make(documentsDict),
		refsInserted:   make(documentsDict),
	}

	// gather data from files
	for _, name := range names {
		if err := f.loadFile(name, &ctx); err != nil {
			return fmt.Errorf("unable to load fixture %s: %s", name, err.Error())
		}
	}

	return f.loadCollections(&ctx)
}

func (f *Loader) loadFile(name string, ctx *loadContext) error {
	candidates := []string{
		filepath.Join(f.location, name),
		filepath.Join(f.location, name+".yml"),
		filepath.Join(f.location, name+".yaml"),
	}

	var err error
	var file string
	for _, candidate := range candidates {
		if _, err = os.Stat(candidate); err == nil {
			file = candidate

			break
		}
	}
	if err != nil {
		return err
	}

	// skip previously loaded files
	if inArray(file, ctx.files) {
		return nil
	}

	if f.debug {
		fmt.Println("Loading", file)
	}

	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	ctx.files = append(ctx.files, file)

	return f.loadYml(data, ctx)
}

func (f *Loader) loadYml(data []byte, ctx *loadContext) error {
	// read yml into struct
	var loadedFixture fixture
	if err := yamlcompat.Unmarshal(data, &loadedFixture); err != nil {
		return err
	}

	// load inherits
	for _, inheritFile := range loadedFixture.Inherits {
		if err := f.loadFile(inheritFile, ctx); err != nil {
			return err
		}
	}

	// loadedFixture.templates
	// yaml.MapSlice{
	//    string => yaml.MapSlice{	--- template name
	//        string => interface{}	--- field name: value
	//    }
	// }
	for _, template := range loadedFixture.Templates {
		name, ok := template.Key.(string)
		if !ok {
			return errors.New("expected string template name")
		}
		if _, ok := ctx.refsDefinition[name]; ok {
			return fmt.Errorf("unable to load template %s: duplicating ref name", name)
		}

		fields, ok := template.Value.(yamlcompat.MapSlice)
		if !ok {
			return fmt.Errorf("expected map as template %s", name)
		}
		doc := make(document, len(fields))
		for _, field := range fields {
			key, ok := field.Key.(string)
			if !ok {
				return fmt.Errorf("expected string key in template %s", name)
			}
			doc[key] = yamlcompat.Normalize(field.Value)
		}

		if base, ok := doc["$extend"]; ok {
			base, ok := base.(string)
			if !ok {
				return fmt.Errorf("expected string $extend in template %s", name)
			}
			baseDoc, err := f.resolveReference(ctx.refsDefinition, base)
			if err != nil {
				return err
			}
			maps.Copy(baseDoc, doc)
			doc = baseDoc
		}
		ctx.refsDefinition[name] = doc

		if f.debug {
			rowJson, _ := json.Marshal(doc)
			fmt.Printf("Populating ref %s as %s from template\n", name, string(rowJson))
		}
	}

	// loadedFixture.collections
	// yaml.MapSlice{
	//    string => []interface{		--- collection name
	//        yaml.MapSlice{			--- document
	//            string => interface{}	--- field name: value
	//        }
	//    }
	// }
	for _, sourceCollection := range loadedFixture.Collections {
		sourceDocuments, ok := sourceCollection.Value.([]any)
		if !ok {
			return errors.New("expected array at root level")
		}

		documents := make(collection, len(sourceDocuments))
		for i := range sourceDocuments {
			sourceFields, ok := yamlcompat.Normalize(sourceDocuments[i]).(map[string]any)
			if !ok {
				return errors.New("expected map as document")
			}
			fields := make(document, len(sourceFields))
			maps.Copy(fields, sourceFields)
			documents[i] = fields
		}

		lc := loadedCollection{
			name:      newCollectionName(fmt.Sprint(sourceCollection.Key)),
			documents: documents,
		}
		ctx.collections = append(ctx.collections, lc)
	}

	return nil
}

func (f *Loader) loadCollections(ctx *loadContext) error {
	// truncate first
	if err := f.truncateCollections(ctx.collections); err != nil {
		return err
	}

	// then load data
	for _, cl := range ctx.collections {
		if len(cl.documents) == 0 {
			continue
		}

		if err := f.loadCollection(ctx, cl); err != nil {
			return fmt.Errorf("failed to load collection '%s' because:\n%w", cl.name.getFullName(), err)
		}
	}

	return nil
}

// truncateCollections truncates collection.
func (f *Loader) truncateCollections(collections []loadedCollection) error {
	truncatedCollections := make(map[string]bool)
	for _, cl := range collections {
		if _, ok := truncatedCollections[cl.name.getFullName()]; ok {
			// already truncated
			continue
		}

		if err := f.client.Truncate(cl.name.database, cl.name.name); err != nil {
			return err
		}

		truncatedCollections[cl.name.getFullName()] = true
	}

	return nil
}

func (f *Loader) loadCollection(ctx *loadContext, cl loadedCollection) error {
	// $extend keyword allows, to import values from a named row
	for i, doc := range cl.documents {
		base, ok := doc["$extend"]
		if !ok {
			continue
		}

		baseName, ok := base.(string)
		if !ok {
			return fmt.Errorf("expected string $extend in collection %s", cl.name.getFullName())
		}
		baseDoc, err := f.resolveReference(ctx.refsDefinition, baseName)
		if err != nil {
			return err
		}

		maps.Copy(baseDoc, doc)

		cl.documents[i] = baseDoc
	}

	query, err := f.buildInsertQuery(ctx, cl)
	if err != nil {
		return err
	}
	insertedDocs, err := f.client.InsertDocuments(cl.name.database, cl.name.name, query)
	if err != nil {
		return err
	}

	// reading results
	// here I assume that returning rows go in the same
	// order as values were passed to INSERT statement
	for i, doc := range cl.documents {
		docName, ok := doc["$name"]
		if !ok {
			continue
		}

		name, ok := docName.(string)
		if !ok {
			return errors.New("expected string $name")
		}

		if _, ok := ctx.refsDefinition[name]; ok {
			return fmt.Errorf("duplicating ref name %s", name)
		}
		// add to references
		ctx.refsDefinition[name] = doc
		if f.debug {
			docJson, _ := json.Marshal(doc)
			fmt.Printf("Populating ref %s as %s from doc definition\n", name, string(docJson))
		}
		values := insertedDocs[i]
		ctx.refsInserted[name] = values
		if f.debug {
			valuesJson, _ := json.Marshal(values)
			fmt.Printf("Populating ref %s as %s from inserted values\n", name, string(valuesJson))
		}
	}

	return nil
}

// buildInsertQuery builds query for data insertion
// based on values read from yaml.
func (f *Loader) buildInsertQuery(ctx *loadContext, cl loadedCollection) ([]map[string]any, error) {
	// first pass, collecting all the fields
	var fields []string
	fieldPresence := make(map[string]bool)
	for _, doc := range cl.documents {
		for name := range doc {
			if name != "" && name[0] == '$' {
				continue
			}
			if _, ok := fieldPresence[name]; !ok {
				fieldPresence[name] = true
				fields = append(fields, name)
			}
		}
	}
	sort.Strings(fields)

	// second pass, collecting values
	documents := make([]map[string]any, len(cl.documents))
	for i, doc := range cl.documents {
		valuesDoc := make(map[string]any, len(doc))
		for _, name := range fields {
			value, present := doc[name]
			if !present {
				continue
			}

			// resolve references
			if stringValue, ok := value.(string); ok {
				if stringValue != "" && stringValue[0] == '$' {
					var err error
					valuesDoc[name], err = f.resolveFieldReference(ctx.refsInserted, stringValue)
					if err != nil {
						return nil, err
					}

					continue
				}
			}
			valuesDoc[name] = value
		}
		documents[i] = valuesDoc
	}

	return documents, nil
}

// resolveReference finds previously stored reference by its name.
func (f *Loader) resolveReference(refs documentsDict, refName string) (document, error) {
	target, ok := refs[refName]
	if !ok {
		return nil, fmt.Errorf("undefined reference %s", refName)
	}

	// make a copy of referencing data to prevent spoiling the source
	// by the way removing $-records from base row
	targetCopy := make(document, len(target))
	for k, v := range target {
		if k == "" || k[0] != '$' {
			targetCopy[k] = v
		}
	}

	return targetCopy, nil
}

// resolveFieldReference finds previously stored reference by name
// and return value of its field.
func (f *Loader) resolveFieldReference(refs documentsDict, ref string) (any, error) {
	parts := strings.SplitN(ref, ".", 2)
	if len(parts) < 2 || len(parts[0]) < 2 || len(parts[1]) < 1 {
		return nil, fmt.Errorf("invalid reference %s, correct form is $refName.field", ref)
	}
	// remove leading $
	refName := parts[0][1:]
	target, ok := refs[refName]
	if !ok {
		return nil, fmt.Errorf("undefined reference %s", refName)
	}
	value, ok := target[parts[1]]
	if !ok {
		return nil, fmt.Errorf("undefined reference field %s", parts[1])
	}

	return value, nil
}

// inArray checks whether the needle is present in haystack slice.
func inArray(needle string, haystack []string) bool {
	return slices.Contains(haystack, needle)
}
