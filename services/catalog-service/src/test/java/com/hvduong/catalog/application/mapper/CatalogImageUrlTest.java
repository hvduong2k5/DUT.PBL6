package com.hvduong.catalog.application.mapper;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;

import com.hvduong.catalog.common.constant.CatalogConstants;

import org.junit.jupiter.api.Test;

class CatalogImageUrlTest {
  @Test
  void resolvesOnlyBundledIllustrationsAgainstStorefront() {
    String key = "images/catalog/v1/me-xung-gion-150-g.webp";
    assertEquals(CatalogConstants.STOREFRONT_ORIGIN + "/" + key, AdminCatalogMapper.imageUrl(key));
    assertEquals(
        CatalogConstants.MEDIA_BASE_URL + "uploads/tea.jpg",
        AdminCatalogMapper.imageUrl("uploads/tea.jpg"));
    String legacy = "https://lh3.googleusercontent.com/tea.jpg";
    assertEquals(legacy, AdminCatalogMapper.imageUrl(legacy));
    assertNull(AdminCatalogMapper.imageUrl(null));
  }
}
