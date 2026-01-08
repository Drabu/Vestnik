package db

import (
	"context"
	"fmt"
	"os"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

type Neo4jClient struct {
	Driver neo4j.DriverWithContext
}

func NewNeo4jClient() (*Neo4jClient, error) {
	uri := os.Getenv("NEO4J_URI")
	if uri == "" {
		uri = "bolt://localhost:7687"
	}

	username := os.Getenv("NEO4J_USERNAME")
	if username == "" {
		username = "neo4j"
	}

	password := os.Getenv("NEO4J_PASSWORD")
	if password == "" {
		return nil, fmt.Errorf("NEO4J_PASSWORD environment variable not set")
	}

	driver, err := neo4j.NewDriverWithContext(uri, neo4j.BasicAuth(username, password, ""))
	if err != nil {
		return nil, fmt.Errorf("failed to create neo4j driver: %w", err)
	}

	return &Neo4jClient{Driver: driver}, nil
}

func (c *Neo4jClient) VerifyConnection(ctx context.Context) error {
	return c.Driver.VerifyConnectivity(ctx)
}

func (c *Neo4jClient) Close(ctx context.Context) error {
	return c.Driver.Close(ctx)
}

func (c *Neo4jClient) GetUserAlexaCode(ctx context.Context, userID string) (string, error) {
	session := c.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	result, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		query := `MATCH (u:User {id: $id}) RETURN u.alexaAccessCode as code`
		result, err := tx.Run(ctx, query, map[string]interface{}{"id": userID})
		if err != nil {
			return "", err
		}

		if result.Next(ctx) {
			record := result.Record()
			code, _ := record.Get("code")
			if code == nil {
				return "", nil
			}
			return code.(string), nil
		}
		return "", fmt.Errorf("user not found")
	})

	if err != nil {
		return "", err
	}
	return result.(string), nil
}
