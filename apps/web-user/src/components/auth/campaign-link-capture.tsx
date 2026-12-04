"use client";

import { useEffect } from "react";
import { rememberCheckoutCampaign } from "@/lib/checkout/campaign";

export function CampaignLinkCapture() {
  useEffect(rememberCheckoutCampaign, []);
  return null;
}
