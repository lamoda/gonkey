package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Client struct {
	*mongo.Client
}

func New(client *mongo.Client) *Client {
	return &Client{
		Client: client,
	}
}

func (c *Client) Truncate(database, collection string) error {
	cl := c.Client.Database(database).Collection(collection)

	return cl.Drop(context.Background())
}

func (c *Client) InsertDocuments(database, collection string, documents []map[string]any) ([]map[string]any, error) {
	cl := c.Client.Database(database).Collection(collection)
	insertResult, err := cl.InsertMany(context.Background(), sliceToInterfaces(documents))
	if err != nil {
		return nil, err
	}

	filter := bson.M{"_id": bson.M{"$in": insertResult.InsertedIDs}}
	cursor, err := cl.Find(context.Background(), filter)
	if err != nil {
		return nil, err
	}

	result := make([]map[string]any, len(insertResult.InsertedIDs))
	if err := cursor.All(context.Background(), &result); err != nil {
		return nil, err
	}

	result = sortedByInserted(insertResult.InsertedIDs, result)

	return result, err
}

func sortedByInserted(ids []any, documents []map[string]any) []map[string]any {
	idMap := make(map[any]map[string]any)
	result := make([]map[string]any, len(ids))

	for _, doc := range documents {
		idMap[doc["_id"]] = doc
	}

	for i, id := range ids {
		result[i] = idMap[id]
	}

	return result
}

func sliceToInterfaces(elements []map[string]any) []any {
	result := make([]any, 0, len(elements))
	for _, el := range elements {
		result = append(result, el)
	}

	return result
}
