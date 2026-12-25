export type CustomerStatus = "ACTIVE" | "PENDING_VERIFICATION" | "SUSPENDED" | "DELETED";

export interface AdminCustomer {
  id: string;
  userId: string;
  fullName: string;
  phoneNumber: string;
  email: string;
  gender: string;
  status: CustomerStatus;
  createdAt: string;
  updatedAt: string;
}

export interface CustomerListResult {
  items: AdminCustomer[];
  limit: number;
  offset: number;
  total: number;
}

export class CustomerApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestId?: string
  ) {
    super(message);
    this.name = "CustomerApiError";
  }
}

export const CUSTOMER_STATUS_LABELS: Record<CustomerStatus, string> = {
  ACTIVE: "Đang hoạt động",
  PENDING_VERIFICATION: "Chờ xác minh",
  SUSPENDED: "Đã tạm khóa",
  DELETED: "Đã xóa"
};
