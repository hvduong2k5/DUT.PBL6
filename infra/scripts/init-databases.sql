-- Script khởi tạo nhiều Cơ sở dữ liệu riêng biệt cho các Microservices (Database-per-Service Pattern)
-- Chỉ chạy một lần khi volume Postgres trống (docker-entrypoint-initdb.d).
-- Tên cơ sở dữ liệu khớp với DATABASE_URL trong .env.example của từng service;
-- các tên om_*_db cũ được giữ để tương thích với cấu hình đã dùng trước đây.

CREATE DATABASE om_identity_db;
CREATE DATABASE identity_db;
CREATE DATABASE om_catalog_db;
CREATE DATABASE catalog_db;
CREATE DATABASE om_order_db;
CREATE DATABASE om_payment_db;
CREATE DATABASE om_inventory_db;
CREATE DATABASE fulfillment_db;
CREATE DATABASE fulfillment_local;
CREATE DATABASE om_shipping_db;
CREATE DATABASE shipping_db;
CREATE DATABASE om_analytics_db;
CREATE DATABASE om_media_db;
CREATE DATABASE om_traceability_db;
CREATE DATABASE ai_db;
CREATE DATABASE audit_db;
CREATE DATABASE care_db;
CREATE DATABASE content_db;
CREATE DATABASE keycloak_db;
CREATE DATABASE marketing_db;
CREATE DATABASE om_marketing_db;
CREATE DATABASE notification_db;
CREATE DATABASE notification;
CREATE DATABASE procurement_db;
CREATE DATABASE profile_db;
CREATE DATABASE promotion_db;

-- Cấp quyền
GRANT ALL PRIVILEGES ON DATABASE om_identity_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE identity_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE om_catalog_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE catalog_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE om_order_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE om_payment_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE om_inventory_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE fulfillment_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE fulfillment_local TO postgres;
GRANT ALL PRIVILEGES ON DATABASE om_shipping_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE shipping_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE om_analytics_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE om_media_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE om_traceability_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE ai_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE audit_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE care_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE content_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE keycloak_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE marketing_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE om_marketing_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE notification_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE notification TO postgres;
GRANT ALL PRIVILEGES ON DATABASE procurement_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE profile_db TO postgres;
GRANT ALL PRIVILEGES ON DATABASE promotion_db TO postgres;
