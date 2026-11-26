package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"app/internal/application"
	"app/internal/cryptoutil"
	utils2 "app/internal/infra"
	v1 "app/internal/routes/v1"

	"github.com/joho/godotenv"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Latest updates
// Minor: New account security features and HTML email templates
const version = "3.18.6"

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "version", "--version", "-v":
			fmt.Println("Running EduLink v" + version)
			os.Exit(0)
		}
	}

	fmt.Printf("Starting EduLink API v%s...\n", version)

	// Load .env
	if err := godotenv.Load(); err != nil {
		log.Println("No .env found, using loaded variables instead.")
	}

	// Load app encryption key
	_, err := cryptoutil.LoadAppEncKey()
	if err != nil {
		log.Fatal(err)
	}

	// Connect to DB
	db := utils2.InitDB()
	defer func() { _ = db.Close() }()
	sslMode := os.Getenv("SSL_MODE")
	if sslMode == "" {
		sslMode = "disable"
	}
	fmt.Printf("Connected to DB with SSL mode `%s`.\n", sslMode)

	// Init snowflake gen
	ctx := context.Background()
	sf, lease, err := utils2.InitSF(ctx, db)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = lease.Release(context.Background()) }()

	go func() {
		err := <-lease.Lost()
		log.Fatalf("Snowflake machine ID lease lost: %v", err)
	}()
	fmt.Printf("Machine ID: %d\nOwner: %s\n", lease.ID, lease.OwnerID)

	// Init S3
	s3Endpoint := os.Getenv("S3_ENDPOINT")
	accessKeyID := os.Getenv("S3_ACCESS_KEY_ID")
	secretAccessKey := os.Getenv("S3_SECRET_ACCESS_KEY")
	awsSsl := os.Getenv("S3_SSL") == "true"
	s3, err := minio.New(s3Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKeyID, secretAccessKey, ""),
		Secure: awsSsl,
	})
	if err != nil {
		log.Fatal(err)
	}

	trustForwardedFor := os.Getenv("TRUST_X_FORWARDED_FOR") == "true"

	// Init app
	app := application.New(db, sf, s3)

	// Init routes
	r := v1.NewRouter(db, sf, s3, app, trustForwardedFor)

	// Start server
	port := fmt.Sprintf(":%s", os.Getenv("APP_PORT"))
	appHostOverride := os.Getenv("APP_HOST_OVERRIDE")
	if appHostOverride != "" {
		port = appHostOverride
	}

	fmt.Printf("Listening on %s.\n", port)
	if err := http.ListenAndServe(port, r); err != nil {
		log.Fatal(err)
	}
}
