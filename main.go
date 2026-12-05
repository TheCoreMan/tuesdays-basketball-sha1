package main

import (
	"context"
	"log"
	"net"
	"os"
	"strconv"

	"go.laravel.com/config"
)

func main() {
	env := config.ReadEnv(os.Getenv("APP_BASE_PATH"))
	app, err := newApp(context.Background(), env)
	if err != nil {
		log.Fatal(err)
	}
	server := app.Config().Server
	err = app.Serve(context.Background(), net.JoinHostPort(server.Host, strconv.Itoa(server.Port)))
	closeErr := app.Close()
	if err != nil {
		log.Fatal(err)
	}
	if closeErr != nil {
		log.Fatal(closeErr)
	}
}
