// Command loyalty-earn delivers one completed order, including safe replays.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/loyalty"
)

func main() {
	if len(os.Args) != 2 || os.Getenv("DATABASE_URL") == "" {
		fmt.Fprintln(os.Stderr, "expected one order ID and a database connection")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "order database unavailable")
		os.Exit(1)
	}
	defer conn.Close(ctx)
	publisher := loyalty.Publisher{Origin: os.Getenv("ORDER_LOYALTY_ORIGIN"), Token: os.Getenv("PROMOTION_LOYALTY_ORDER_TOKEN"), Policy: os.Getenv("ORDER_LOYALTY_POLICY_VERSION")}
	receipt, err := publisher.Publish(ctx, conn, os.Args[1])
	if errors.Is(err, pgx.ErrNoRows) {
		fmt.Println("not eligible")
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "reward delivery failed (%T)\n", err)
		os.Exit(1)
	}
	fmt.Printf("basis=%d points=%d replay=%t\n", receipt.Basis, receipt.Points, receipt.Replay)
}
