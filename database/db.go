package database

import (
	"context"
	"fmt"
	"time"

	"tlacuache-backend/config"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type DBConnections struct {
	PG    *pgxpool.Pool
	Mongo *mongo.Database
}

func ConnectAll(cfg *config.Config) (*DBConnections, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 1. Conexión a PostgreSQL
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s&search_path=%s",
		cfg.Database.Postgres.User,
		cfg.Database.Postgres.Password,
		cfg.Database.Postgres.Host,
		cfg.Database.Postgres.Port,
		cfg.Database.Postgres.DBName,
		cfg.Database.Postgres.SSLMode,
		cfg.Database.Postgres.Schema,
	)

	pgPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("error conectando a PostgreSQL: %w", err)
	}
	if err := pgPool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping fallido a PostgreSQL: %w", err)
	}

	// 2. Conexión a MongoDB
	mongoOpts := options.Client().ApplyURI(cfg.Database.MongoDB.URI)
	mongoClient, err := mongo.Connect(ctx, mongoOpts)
	if err != nil {
		return nil, fmt.Errorf("error conectando a MongoDB: %w", err)
	}
	if err := mongoClient.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("ping fallido a MongoDB: %w", err)
	}

	return &DBConnections{
		PG:    pgPool,
		Mongo: mongoClient.Database(cfg.Database.MongoDB.Database),
	}, nil
}