// Cause-specific Vietnamese messages for Care staff errors, shared by the
// support and care-returns BFF handlers and their workspaces.
//
// Identity authenticates the employee before relaying to Care, so only
// AUTH_REQUIRED / UNAUTHENTICATED from Identity mean the browser session is
// gone. A Care-side rejection of the relayed token arrives as
// CARE_UPSTREAM_AUTH_REJECTED (502) or CARE_STAFF_AUTH_NOT_CONFIGURED (503):
// the session is still valid and the fix is Care OIDC configuration
// (CARE_OIDC_ISSUER / CARE_OIDC_JWKS_URL / CARE_OIDC_AUDIENCE), so it must
// never be rendered as "session expired".
export function careErrorMessage(status: number, code?: string): string {
  switch (code) {
    case "AUTH_REQUIRED":
    case "UNAUTHENTICATED":
      return "Phiên đăng nhập không còn hiệu lực. Vui lòng đăng nhập lại bằng tài khoản nhân viên.";
    case "CARE_UPSTREAM_AUTH_REJECTED":
      return "Phiên đăng nhập vẫn còn hiệu lực, nhưng dịch vụ Care từ chối xác thực nội bộ (kiểm tra CARE_OIDC_ISSUER, CARE_OIDC_JWKS_URL, CARE_OIDC_AUDIENCE). Báo quản trị hệ thống.";
    case "CARE_STAFF_AUTH_NOT_CONFIGURED":
      return "Dịch vụ Care chưa cấu hình xác thực nhân viên (thiếu CARE_OIDC_ISSUER). Báo quản trị hệ thống.";
    case "FORBIDDEN":
    case "PERMISSION_FORBIDDEN":
      return "Tài khoản nhân viên không đủ quyền hoặc phạm vi GLOBAL cho thao tác Care này.";
    case "NOT_FOUND":
      return "Hồ sơ không tồn tại hoặc tính năng Care chưa được bật.";
    case "RATE_LIMITED":
      return "Đang giới hạn yêu cầu. Chờ rồi thử lại đúng yêu cầu cũ.";
    case "CARE_UPSTREAM_UNAVAILABLE":
    case "CARE_IDENTITY_UNAVAILABLE":
    case "DEPENDENCY_UNAVAILABLE":
      return "Chưa kết nối được dịch vụ Care. Thử lại sau.";
    case "CARE_INVALID_RESPONSE":
      return "Dịch vụ Care trả phản hồi không hợp lệ (CARE_INVALID_RESPONSE) — kiểm tra IDENTITY_CARE_API_URL của identity có trỏ đúng origin nội bộ của Care không. Phiên đăng nhập vẫn còn hiệu lực; báo quản trị hệ thống.";
    case "INTERNAL_ERROR":
    case "CARE_UPSTREAM_ERROR":
      return `Dịch vụ Care gặp lỗi nội bộ (${code}). Phiên đăng nhập vẫn còn hiệu lực; thử lại sau hoặc báo quản trị hệ thống kèm mã lỗi này.`;
    default:
      break;
  }
  if (status === 401) return "Phiên đăng nhập không còn hiệu lực. Vui lòng đăng nhập lại bằng tài khoản nhân viên.";
  if (status === 403) return "Tài khoản nhân viên không đủ quyền hoặc phạm vi GLOBAL cho thao tác Care này.";
  if (status === 404) return "Hồ sơ không tồn tại hoặc tính năng Care chưa được bật.";
  if (status === 409) return "Hồ sơ hoặc nội dung yêu cầu đã thay đổi. Tải lại trước khi thao tác mới.";
  if (status === 429) return "Đang giới hạn yêu cầu. Chờ rồi thử lại đúng yêu cầu cũ.";
  if (status >= 500) return "Dịch vụ Care chưa xử lý được yêu cầu. Phiên đăng nhập vẫn còn hiệu lực; thử lại sau hoặc báo quản trị hệ thống.";
  return "Không thể xử lý yêu cầu Care. Kiểm tra quyền hoặc thử lại yêu cầu cũ.";
}
