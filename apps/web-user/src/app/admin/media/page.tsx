import type { Metadata } from "next";
import { MediaAccessGate } from "@/features/employee/media/media-access-gate";
import { MediaWorkspace } from "@/features/employee/media/media-workspace";
import "@/features/employee/media/media.css";

export const metadata: Metadata = { title: "Quản lý tệp media" };

export default function AdminMediaPage() {
  return (
    <MediaAccessGate>
      <MediaWorkspace />
    </MediaAccessGate>
  );
}
