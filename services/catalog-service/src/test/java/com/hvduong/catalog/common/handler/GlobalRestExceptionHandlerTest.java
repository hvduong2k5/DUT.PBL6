package com.hvduong.catalog.common.handler;

import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import org.junit.jupiter.api.Test;
import org.springframework.http.HttpMethod;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.servlet.resource.NoResourceFoundException;

class GlobalRestExceptionHandlerTest {
  @RestController
  static class UnmappedResource {
    @GetMapping("/api/v1/products/")
    void missing() throws NoResourceFoundException {
      throw new NoResourceFoundException(HttpMethod.GET, "api/v1/products/");
    }
  }

  @Test
  void unmappedResourceReturnsSafeNotFoundEnvelope() throws Exception {
    MockMvcBuilders.standaloneSetup(new UnmappedResource())
        .setControllerAdvice(new GlobalRestExceptionHandler())
        .build()
        .perform(get("/api/v1/products/"))
        .andExpect(status().isNotFound())
        .andExpect(jsonPath("$.code").value("CATALOG_ROUTE_NOT_FOUND"))
        .andExpect(jsonPath("$.requestId").isNotEmpty())
        .andExpect(jsonPath("$.message").value("Không tìm thấy đường dẫn Catalog."));
  }
}
