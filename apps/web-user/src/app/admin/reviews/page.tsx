import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { ReviewDesk } from "@/features/reviews/admin";

export const metadata={title:"Đánh giá sản phẩm · Gói Huế"};
export default function Page(){
 return <EmployeePermissionGate permission="REVIEW_VIEW"><ReviewDesk/></EmployeePermissionGate>
}
