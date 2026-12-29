// Command qa-cod imports one simulated carrier statement on a sandbox host.
// It is deliberately absent from the production image and public HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/omamx/order-service/internal/app"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "COD statement refused (%T)\n", err)
		os.Exit(1)
	}
	fmt.Println("COD statement reconciled")
}

func run() error {
	cfg, err := app.LoadConfig()
	if err != nil {
		return err
	}
	if len(os.Args) != 6 || cfg.Mode != "sandbox" || cfg.CatalogShippingCarrier != "FAKE" || os.Getenv("ORDER_SIMULATOR_ENABLED") != "true" {
		return errors.New("requires sandbox FAKE, order, customer, shipment, statement and amount")
	}
	amount, err := strconv.ParseInt(os.Args[5], 10, 64)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	s, err := app.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer s.Close()
	if s.GuestStore == nil {
		return errors.New("core persistence unavailable")
	}
	return s.GuestStore.Store.ImportFakeCOD(ctx, os.Args[1], os.Args[2], os.Args[3], os.Args[4], amount)
}
