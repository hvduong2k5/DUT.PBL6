CREATE TABLE core_cod_settlements (
    order_id uuid PRIMARY KEY REFERENCES orders(id),
    shipment_id uuid UNIQUE NOT NULL,
    statement_id uuid UNIQUE NOT NULL,
    amount_vnd bigint NOT NULL CHECK (amount_vnd > 0),
    source text NOT NULL CHECK (source = 'FAKE'),
    recorded_at timestamptz NOT NULL
);
