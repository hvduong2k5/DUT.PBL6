package com.hvduong.catalog.common.exception;

import lombok.Getter;

/**
 * Mã lỗi nghiệp vụ của Catalog Service. Mỗi code gồm: protoCode, HTTP status, thông điệp người dùng
 * (tiếng Việt).
 */
@Getter
public enum ErrorCode {

  // ── Lỗi hệ thống dùng chung (1 - 99) ─────────────────────────────────────
  INTERNAL_SERVER_ERROR(1, 500, "Hệ thống gặp sự cố, vui lòng thử lại sau."),
  INVALID_ARGUMENT(2, 400, "Dữ liệu đầu vào không hợp lệ."),
  UNAUTHENTICATED(3, 401, "Bạn chưa đăng nhập hoặc phiên làm việc đã hết hạn."),
  PERMISSION_DENIED(4, 403, "Bạn không có quyền thực hiện thao tác này."),
  RESOURCE_NOT_FOUND(5, 404, "Không tìm thấy tài nguyên yêu cầu."),
  IDEMPOTENCY_CONFLICT(6, 409, "Yêu cầu đang được xử lý hoặc đã hoàn tất trước đó."),
  CIRCUIT_BREAKER_OPEN(7, 503, "Hệ thống đang quá tải, vui lòng thử lại sau giây lát."),
  DEADLINE_EXCEEDED(8, 504, "Yêu cầu đã quá thời gian chờ phản hồi."),

  // ── Lỗi miền Catalog (200 - 299) ─────────────────────────────────────────
  CATALOG_PRICE_TAMPERED(200, 400, "Giá sản phẩm đã thay đổi. Vui lòng kiểm tra lại giỏ hàng."),
  CATALOG_PRODUCT_OUT_OF_SEASON(201, 400, "Sản phẩm này chưa mở bán trong thời điểm hiện tại."),
  CATALOG_VARIANT_MISMATCH(
      202, 400, "Biến thể sản phẩm không khớp với sản phẩm cha. Vui lòng chọn lại."),
  CATALOG_PRODUCT_NOT_FOUND(203, 404, "Không tìm thấy sản phẩm."),
  CATALOG_VARIANT_NOT_FOUND(204, 404, "Không tìm thấy biến thể sản phẩm với mã SKU này."),
  CATALOG_CATEGORY_NOT_FOUND(205, 404, "Không tìm thấy danh mục sản phẩm."),
  CATALOG_PRODUCT_NOT_PUBLIC(206, 403, "Sản phẩm chưa được phê duyệt hoặc đang tạm ngừng bán."),
  CATALOG_SKU_DUPLICATE(207, 409, "Mã SKU này đã tồn tại trong hệ thống."),
  CATALOG_PRODUCT_INVALID_STATE(
      208, 422, "Không thể thực hiện thao tác này với trạng thái hiện tại của sản phẩm."),
  CATALOG_PRICE_NOT_FOUND(209, 404, "Không tìm thấy giá niêm yết cho kênh bán này."),
  CATALOG_SLUG_DUPLICATE(210, 409, "Đường dẫn (slug) này đã được sử dụng bởi sản phẩm khác."),
  CATALOG_VERSION_CONFLICT(
      211, 409, "Sản phẩm đã được người khác cập nhật. Vui lòng tải lại và thử lại."),
  CATALOG_IMAGE_NOT_FOUND(212, 404, "Không tìm thấy ảnh sản phẩm."),
  CATALOG_IMAGE_INVALID(213, 400, "Loại ảnh hoặc trạng thái ảnh không hợp lệ."),
  CATALOG_VARIANT_INVALID(214, 400, "Thông tin biến thể sản phẩm không hợp lệ."),
  CATALOG_CATEGORY_SLUG_DUPLICATE(215, 409, "Đường dẫn này đã được danh mục khác sử dụng."),
  CATALOG_CATEGORY_IN_USE(216, 409, "Không thể xóa danh mục đang có sản phẩm hoặc danh mục con."),
  CATALOG_PRICE_OVERLAP_CONFLICT(
      217, 409, "Khoảng thời gian hiệu lực bị trùng lặp với bản giá đã tồn tại trên kênh này."),
  CATALOG_PRICE_CANNOT_DELETE_ACTIVE(
      218, 422, "Chỉ có thể hủy bản ghi giá chưa tới thời điểm hiệu lực."),
  CATALOG_CATEGORY_SEARCH_REQUIRES_FLAT_FORMAT(
      219, 400, "Tìm kiếm danh mục theo từ khóa chỉ hỗ trợ định dạng phẳng (format=flat)."),
  CATALOG_IMAGE_NOT_SCANNED(
      220, 422, "Ảnh chưa được quét an toàn mã độc hoặc quét không đạt (scan_status != CLEAN)."),
  CATALOG_IMAGE_NOT_PENDING_REVIEW(221, 400, "Ảnh không ở trạng thái chờ duyệt (PENDING_REVIEW)."),
  CATALOG_IMAGE_CANNOT_SELF_REVIEW(
      222, 403, "Người tải ảnh lên không được phép tự phê duyệt ảnh (Separation of Duties)."),
  CATALOG_IMAGE_APPROVED_ROLE_CHANGE_FORBIDDEN(
      223,
      403,
      "Không thể chuyển ảnh đã duyệt thành COVER qua PATCH. Thao tác cần quyền CATALOG_APPROVE."),
  CHANNEL_ACCESS_DENIED(224, 403, "Không có quyền truy cập bảng giá của kênh này."),
  CATALOG_SKU_PRICE_REQUIRED(225, 422, "SKU cần có giá D2C_WEB đang hiệu lực trước khi mở bán.");

  private final int protoCode;
  private final int httpStatus;
  private final String userMessage;

  ErrorCode(int protoCode, int httpStatus, String userMessage) {
    this.protoCode = protoCode;
    this.httpStatus = httpStatus;
    this.userMessage = userMessage;
  }
}
