package com.hvduong.catalog.repository.mybatis;

import static org.junit.jupiter.api.Assertions.*;

import com.hvduong.catalog.config.UuidTypeHandler;
import com.hvduong.catalog.domain.entity.Product;

import java.sql.DriverManager;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.UUID;

import org.apache.ibatis.builder.xml.XMLMapperBuilder;
import org.apache.ibatis.datasource.unpooled.UnpooledDataSource;
import org.apache.ibatis.mapping.Environment;
import org.apache.ibatis.session.Configuration;
import org.apache.ibatis.session.SqlSessionFactoryBuilder;
import org.apache.ibatis.transaction.jdbc.JdbcTransactionFactory;
import org.flywaydb.core.Flyway;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable;

@EnabledIfEnvironmentVariable(named = "CATALOG_TEST_JDBC_URL", matches = ".+")
class PublicCatalogPaginationIntegrationTest {
  @Test
  void searchAndPaginationRemainStableWithEqualTimestampsAndPrices() throws Exception {
    String base = System.getenv("CATALOG_TEST_JDBC_URL");
    String schema = "catalog_paging_" + UUID.randomUUID().toString().replace("-", "");
    try (var admin = DriverManager.getConnection(base);
        var statement = admin.createStatement()) {
      statement.execute("CREATE SCHEMA " + schema);
      String url = base + (base.contains("?") ? "&" : "?") + "currentSchema=" + schema;
      try {
        Flyway.configure().dataSource(url, null, null).schemas(schema).load().migrate();
        UUID category = UUID.randomUUID();
        Map<UUID, Long> prices = new HashMap<>();
        try (var connection = DriverManager.getConnection(url);
            var sql = connection.createStatement()) {
          sql.execute(
              "INSERT INTO categories(id,name,slug) VALUES('"
                  + category
                  + "','Fixture','fixture-"
                  + category
                  + "')");
          for (int i = 1; i <= 26; i++) {
            UUID id = new UUID(0, i);
            UUID variant = new UUID(1, i);
            long price = 1000 + (i % 4) * 100;
            if (i <= 20) prices.put(id, price);
            String approval = i == 21 ? "DRAFT" : "APPROVED";
            sql.execute(
                "INSERT INTO products(id,category_id,name,slug,approval_status,created_by,created_at) VALUES('"
                    + id
                    + "','"
                    + category
                    + "','Mè xửng đậm','fixture-"
                    + i
                    + "','"
                    + approval
                    + "','fixture','2026-12-14T00:00:00Z')");
            sql.execute(
                "INSERT INTO product_variants(id,product_id,sku_code,variant_name,weight_value) VALUES('"
                    + variant
                    + "','"
                    + id
                    + "','FIXTURE-"
                    + i
                    + "','Fixture',100)");
            if (i != 22) {
              String channel = i == 25 ? "MOBILE_APP" : "D2C_WEB";
              String status = i == 26 ? "SUPERSEDED" : "ACTIVE";
              String from = i == 23 ? "NOW()+interval '1 day'" : "NOW()-interval '2 days'";
              String until = i == 24 ? "NOW()-interval '1 day'" : "NULL";
              sql.execute(
                  "INSERT INTO channel_prices(variant_id,channel,amount_units,created_by,status,effective_from,effective_to) VALUES('"
                      + variant
                      + "','"
                      + channel
                      + "',"
                      + price
                      + ",'fixture','"
                      + status
                      + "',"
                      + from
                      + ","
                      + until
                      + ")");
            }
          }
          try (var result = sql.executeQuery("SELECT catalog_search_fold('ĐẶC SẢN đậm')")) {
            assertTrue(result.next());
            assertEquals("dac san dam", result.getString(1));
          }
        }
        var configuration =
            new Configuration(
                new Environment(
                    "fixture",
                    new JdbcTransactionFactory(),
                    new UnpooledDataSource("org.postgresql.Driver", url, null, null)));
        configuration.getTypeHandlerRegistry().register(UuidTypeHandler.class);
        try (var stream = getClass().getResourceAsStream("/mapper/sql/ProductMapper.xml")) {
          new XMLMapperBuilder(
                  stream,
                  configuration,
                  "mapper/sql/ProductMapper.xml",
                  configuration.getSqlFragments())
              .parse();
        }
        try (var stream = getClass().getResourceAsStream("/mapper/sql/ChannelPriceMapper.xml")) {
          new XMLMapperBuilder(
                  stream,
                  configuration,
                  "mapper/sql/ChannelPriceMapper.xml",
                  configuration.getSqlFragments())
              .parse();
        }
        try (var session = new SqlSessionFactoryBuilder().build(configuration).openSession()) {
          ProductMapper mapper = session.getMapper(ProductMapper.class);
          ChannelPriceMapper priceMapper = session.getMapper(ChannelPriceMapper.class);
          assertTrue(
              priceMapper.findActiveByVariantAndChannel(new UUID(1, 21), "D2C_WEB").isPresent(),
              "Draft product approval does not affect price eligibility");
          for (int i = 22; i <= 26; i++) {
            assertTrue(
                priceMapper.findActiveByVariantAndChannel(new UUID(1, i), "D2C_WEB").isEmpty(),
                "Ineligible price fixture " + i);
          }
          for (String keyword : List.of("me xung", "mè xửng", "me\u0300 xu\u031b\u0309ng")) {
            assertEquals(
                20, mapper.countPublicProducts(keyword, category, null, null, null, "D2C_WEB"));
            for (String sort : List.of("NEWEST", "BEST_SELLING", "PRICE_ASC", "PRICE_DESC")) {
              List<UUID> actual = new ArrayList<>();
              for (int offset = 0; offset < 20; offset += 4) {
                actual.addAll(
                    mapper
                        .findPublicProducts(
                            keyword, category, null, null, null, sort, "D2C_WEB", offset, 4)
                        .stream()
                        .map(Product::getId)
                        .toList());
              }
              assertEquals(20, new HashSet<>(actual).size(), keyword + " " + sort);
              Comparator<UUID> order = Comparator.comparing(UUID::toString);
              if (sort.startsWith("PRICE")) {
                Comparator<UUID> byPrice = Comparator.comparing(prices::get);
                if (sort.equals("PRICE_DESC")) byPrice = byPrice.reversed();
                order = byPrice.thenComparing(order);
              }
              assertEquals(
                  prices.keySet().stream().sorted(order).toList(), actual, keyword + " " + sort);
            }
          }
        }
      } finally {
        statement.execute("DROP SCHEMA " + schema + " CASCADE");
      }
    }
  }
}
