package dynamodb

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func EnsureTables(ctx context.Context, client *dynamodb.Client, tables Tables) error {
	definitions := []struct {
		name string
		key  string
		kind types.ScalarAttributeType
	}{
		{name: tables.Movies, key: "id", kind: types.ScalarAttributeTypeN},
		{name: tables.Jobs, key: "id", kind: types.ScalarAttributeTypeS},
		{name: tables.Idempotency, key: "key", kind: types.ScalarAttributeTypeS},
		{name: tables.Outbox, key: "id", kind: types.ScalarAttributeTypeS},
	}
	for _, definition := range definitions {
		if err := ensureTable(ctx, client, definition.name, definition.key, definition.kind); err != nil {
			return err
		}
	}
	return nil
}

func ensureTable(ctx context.Context, client *dynamodb.Client, name string, key string, kind types.ScalarAttributeType) error {
	_, err := client.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: aws.String(name)})
	if err == nil {
		return nil
	}
	var notFound *types.ResourceNotFoundException
	if !errors.As(err, &notFound) {
		return err
	}

	_, err = client.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(name),
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String(key), AttributeType: kind},
		},
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String(key), KeyType: types.KeyTypeHash},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	if err != nil {
		return err
	}
	waiter := dynamodb.NewTableExistsWaiter(client)
	return waiter.Wait(ctx, &dynamodb.DescribeTableInput{TableName: aws.String(name)}, 30*time.Second)
}
