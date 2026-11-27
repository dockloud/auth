package main

import (
	"log"
	"net"

	myserver "github.com/dockloud/auth/internal/delivery/grpc"
	serviceauth "github.com/dockloud/auth/internal/delivery/grpc/auth"
	"github.com/dockloud/auth/internal/infrastructure/cache/redis"
	"github.com/dockloud/auth/internal/infrastructure/config"
	"github.com/dockloud/auth/internal/infrastructure/database/postgres"
	"github.com/dockloud/auth/internal/infrastructure/user"
	"github.com/dockloud/auth/internal/usecase/auth"
	authv1 "github.com/dockloud/contract/gen/auth/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	conf, err := config.LoadMergedConfig()
	if err != nil {
		log.Fatal("failed to get config")
	}

	db, err := postgres.NewDB(conf.Database.URL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}

	cache, err := redis.NewCache(conf.Redis.URL)
	if err != nil {
		log.Fatalf("failed to connect to cache: %v", err)
	}

	repo := user.NewRepository(db, cache)
	service := auth.NewService(repo, conf.JWT.UserAuthSecret, conf.ID)

	listener, err := net.Listen("tcp", conf.Port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	gwayConf, ok := conf.Dependencies["dockloud-gateway"]
	if !ok {
		log.Fatalf("failed to load dependencies")
	}

	keyring := serviceauth.Keyring{
		gwayConf.ID: {
			ID:      gwayConf.ID,
			Service: gwayConf.Name,
			Secret:  conf.JWT.GatewaySecret,
		},
	}
	interceptor, err := serviceauth.NewKeyringInterceptor(keyring)
	if err != nil {
		log.Fatalf("failed to create interceptor: %v", err)
	}

	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(interceptor))
	healthServer := health.NewServer()

	healthpb.RegisterHealthServer(grpcServer, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	authv1.RegisterAuthServiceServer(grpcServer, myserver.NewAuthServer(*service))

	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
