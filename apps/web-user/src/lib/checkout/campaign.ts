const CAMPAIGN_TOKEN_KEY = "checkout-campaign-token";
const CAMPAIGN_TOKEN = /^[0-9a-f-]{36}\.[0-9]{1,16}\.[0-9a-f]{64}$/;

function validToken(token: string | null): token is string {
  return token !== null && CAMPAIGN_TOKEN.test(token)
    && Number(token.split(".")[1]) > Date.now() / 1000;
}

export function rememberCheckoutCampaign() {
  try {
    const token = new URLSearchParams(window.location.search).get("campaign");
    if (validToken(token)) window.sessionStorage.setItem(CAMPAIGN_TOKEN_KEY, token);
  } catch {
    // Storage may be disabled. Checkout can continue without attribution.
  }
}

export function checkoutCampaignToken(): string | undefined {
  try {
    const token = window.sessionStorage.getItem(CAMPAIGN_TOKEN_KEY);
    return validToken(token) ? token : undefined;
  } catch {
    return undefined;
  }
}
